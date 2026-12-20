package provider

import (
	"context"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	"github.com/pulumi/pulumi-go-provider/infer"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	apiv1 "github.com/xtian/pulumi-chatto/internal/pb/chatto/api/v1"
)

// BotOutboundWebhook manages an outbound webhook endpoint for a managed bot.
// The resource ID is <botUserId>/<webhookId>.
type BotOutboundWebhook struct{}

// BotOutboundWebhookArgs are the inputs of a BotOutboundWebhook.
type BotOutboundWebhookArgs struct {
	Authorization *string `pulumi:"authorization,optional" provider:"secret"`
	BotUserID     string  `pulumi:"botUserId" provider:"replaceOnChanges"`
	Enabled       *bool   `pulumi:"enabled,optional"`
	Name          string  `pulumi:"name" provider:"replaceOnChanges"`
	URL           string  `pulumi:"url"`
}

// BotOutboundWebhookState is the stored state of a BotOutboundWebhook.
type BotOutboundWebhookState struct {
	BotOutboundWebhookArgs
	HasAuthorization bool    `pulumi:"hasAuthorization"`
	SigningSecret    *string `pulumi:"signingSecret,optional" provider:"secret"`
	WebhookID        string  `pulumi:"webhookId"`
}

// Annotate describes the resource in the schema.
func (w *BotOutboundWebhook) Annotate(a infer.Annotator) {
	a.Describe(&w, "An outbound webhook endpoint for a Chatto bot. Chatto POSTs room events to `url` "+
		"signed with `signingSecret`. Deleting the resource revokes the webhook. "+
		"Import with `<botUserId>/<webhookId>`.")
}

// Annotate describes the inputs in the schema.
func (a *BotOutboundWebhookArgs) Annotate(an infer.Annotator) {
	an.Describe(&a.Authorization, "Optional complete Authorization header value (e.g. `Bearer <token>`). "+
		"Chatto never returns it on read.")
	an.Describe(&a.BotUserID, "User ID of the managed bot, e.g. the ID of a Bot resource.")
	an.Describe(&a.Enabled, "Whether event delivery is active. Defaults to `true`.")
	an.Describe(&a.Name, "Display name for the webhook endpoint. Fixed after creation.")
	an.Describe(&a.URL, "Absolute HTTPS destination URL; HTTP is also allowed for localhost.")
}

// Annotate describes the outputs in the schema.
func (s *BotOutboundWebhookState) Annotate(an infer.Annotator) {
	an.Describe(&s.HasAuthorization, "Whether Chatto currently has an Authorization header configured.")
	an.Describe(&s.SigningSecret, "HMAC signing secret Chatto returns once at creation. Unset on imported webhooks.")
	an.Describe(&s.WebhookID, "Endpoint ID assigned by Chatto within the bot.")
}

// Check defaults enabled to true when omitted.
func (BotOutboundWebhook) Check(
	ctx context.Context, req infer.CheckRequest,
) (infer.CheckResponse[BotOutboundWebhookArgs], error) {
	args, failures, err := infer.DefaultCheck[BotOutboundWebhookArgs](ctx, req.NewInputs)
	if args.Enabled == nil {
		enabled := true
		args.Enabled = &enabled
	}

	return infer.CheckResponse[BotOutboundWebhookArgs]{Inputs: args, Failures: failures}, err
}

// Create creates the outbound webhook and keeps its show-once signing secret.
func (BotOutboundWebhook) Create(
	ctx context.Context, req infer.CreateRequest[BotOutboundWebhookArgs],
) (infer.CreateResponse[BotOutboundWebhookState], error) {
	if req.DryRun {
		return infer.CreateResponse[BotOutboundWebhookState]{
			Output: BotOutboundWebhookState{
				BotOutboundWebhookArgs: req.Inputs,
				HasAuthorization:       deref(req.Inputs.Authorization) != "",
			},
		}, nil
	}

	res, err := clientFrom(ctx).bots.CreateBotOutboundWebhook(ctx, connect.NewRequest(&apiv1.CreateBotOutboundWebhookRequest{
		Authorization: deref(req.Inputs.Authorization),
		BotUserId:     req.Inputs.BotUserID,
		Enabled:       deref(req.Inputs.Enabled),
		Name:          req.Inputs.Name,
		Url:           req.Inputs.URL,
	}))
	if err != nil {
		return infer.CreateResponse[BotOutboundWebhookState]{}, err
	}

	webhook := res.Msg.GetWebhook()
	webhookID := webhook.GetId()
	signingSecret := res.Msg.GetSigningSecret()

	return infer.CreateResponse[BotOutboundWebhookState]{
		ID: botOutboundWebhookID(req.Inputs.BotUserID, webhookID),
		Output: BotOutboundWebhookState{
			BotOutboundWebhookArgs: req.Inputs,
			HasAuthorization:       webhook.GetHasAuthorization(),
			SigningSecret:          &signingSecret,
			WebhookID:              webhookID,
		},
	}, nil
}

// Read refreshes the outbound webhook from Chatto. It also serves imports by <botUserId>/<webhookId>.
func (BotOutboundWebhook) Read(
	ctx context.Context, req infer.ReadRequest[BotOutboundWebhookArgs, BotOutboundWebhookState],
) (infer.ReadResponse[BotOutboundWebhookArgs, BotOutboundWebhookState], error) {
	botUserID, webhookID, err := parseBotOutboundWebhookID(req.ID)
	if err != nil {
		return infer.ReadResponse[BotOutboundWebhookArgs, BotOutboundWebhookState]{}, err
	}

	res, err := clientFrom(ctx).bots.GetBotOutboundWebhook(ctx, connect.NewRequest(&apiv1.GetBotOutboundWebhookRequest{
		BotUserId: botUserID,
		WebhookId: webhookID,
	}))
	if isNotFound(err) {
		return infer.ReadResponse[BotOutboundWebhookArgs, BotOutboundWebhookState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[BotOutboundWebhookArgs, BotOutboundWebhookState]{}, err
	}

	webhook := res.Msg.GetWebhook()
	enabled := webhook.GetEnabled()
	// Chatto never returns Authorization on read; preserve state if still set on the server.
	var authorization *string
	if webhook.GetHasAuthorization() {
		authorization = req.State.Authorization
	}

	args := BotOutboundWebhookArgs{
		Authorization: authorization,
		BotUserID:     botUserID,
		Enabled:       &enabled,
		Name:          webhook.GetName(),
		URL:           webhook.GetUrl(),
	}

	return infer.ReadResponse[BotOutboundWebhookArgs, BotOutboundWebhookState]{
		ID:     req.ID,
		Inputs: args,
		State: BotOutboundWebhookState{
			BotOutboundWebhookArgs: args,
			HasAuthorization:       webhook.GetHasAuthorization(),
			SigningSecret:          req.State.SigningSecret,
			WebhookID:              webhookID,
		},
	}, nil
}

// Update patches enabled, url, and authorization in place.
func (BotOutboundWebhook) Update(
	ctx context.Context, req infer.UpdateRequest[BotOutboundWebhookArgs, BotOutboundWebhookState],
) (infer.UpdateResponse[BotOutboundWebhookState], error) {
	state := BotOutboundWebhookState{
		BotOutboundWebhookArgs: req.Inputs,
		HasAuthorization:       deref(req.Inputs.Authorization) != "",
		SigningSecret:          req.State.SigningSecret,
		WebhookID:              req.State.WebhookID,
	}
	if req.DryRun {
		return infer.UpdateResponse[BotOutboundWebhookState]{Output: state}, nil
	}

	update := &apiv1.UpdateBotOutboundWebhookRequest{
		BotUserId:  req.State.BotUserID,
		UpdateMask: &fieldmaskpb.FieldMask{},
		WebhookId:  req.State.WebhookID,
	}

	if deref(req.Inputs.Enabled) != deref(req.State.Enabled) {
		update.Enabled = req.Inputs.Enabled
		update.UpdateMask.Paths = append(update.UpdateMask.Paths, "enabled")
	}
	if req.Inputs.URL != req.State.URL {
		url := req.Inputs.URL
		update.Url = &url
		update.UpdateMask.Paths = append(update.UpdateMask.Paths, "url")
	}
	if deref(req.Inputs.Authorization) != deref(req.State.Authorization) {
		auth := deref(req.Inputs.Authorization)
		update.Authorization = &auth
		update.UpdateMask.Paths = append(update.UpdateMask.Paths, "authorization")
	}

	if len(update.UpdateMask.Paths) == 0 {
		return infer.UpdateResponse[BotOutboundWebhookState]{Output: state}, nil
	}

	res, err := clientFrom(ctx).bots.UpdateBotOutboundWebhook(ctx, connect.NewRequest(update))
	if err != nil {
		return infer.UpdateResponse[BotOutboundWebhookState]{}, err
	}

	state.HasAuthorization = res.Msg.GetWebhook().GetHasAuthorization()
	return infer.UpdateResponse[BotOutboundWebhookState]{Output: state}, nil
}

// Delete revokes the outbound webhook.
func (BotOutboundWebhook) Delete(
	ctx context.Context, req infer.DeleteRequest[BotOutboundWebhookState],
) (infer.DeleteResponse, error) {
	_, err := clientFrom(ctx).bots.RevokeBotOutboundWebhook(ctx, connect.NewRequest(&apiv1.RevokeBotOutboundWebhookRequest{
		BotUserId: req.State.BotUserID,
		WebhookId: req.State.WebhookID,
	}))

	return infer.DeleteResponse{}, ignoreNotFound(err)
}

func botOutboundWebhookID(botUserID, webhookID string) string {
	return botUserID + "/" + webhookID
}

func parseBotOutboundWebhookID(id string) (string, string, error) {
	botUserID, webhookID, ok := strings.Cut(id, "/")
	if !ok || botUserID == "" || webhookID == "" || strings.Contains(webhookID, "/") {
		return "", "", fmt.Errorf("invalid bot outbound webhook ID %q, expected <botUserId>/<webhookId>", id)
	}

	return botUserID, webhookID, nil
}
