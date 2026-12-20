package provider

import "testing"

func TestBotOutboundWebhookIDRoundTrip(t *testing.T) {
	id := botOutboundWebhookID("Ubot", "W123")
	botUserID, webhookID, err := parseBotOutboundWebhookID(id)
	if err != nil {
		t.Fatalf("parseBotOutboundWebhookID(%q) error = %v", id, err)
	}
	if botUserID != "Ubot" || webhookID != "W123" {
		t.Fatalf("parseBotOutboundWebhookID(%q) = (%q, %q), want (Ubot, W123)", id, botUserID, webhookID)
	}
}

func TestParseBotOutboundWebhookIDRejectsInvalid(t *testing.T) {
	for _, invalid := range []string{"", "Ubot", "Ubot/", "/W123", "Ubot/W123/extra"} {
		if _, _, err := parseBotOutboundWebhookID(invalid); err == nil {
			t.Fatalf("parseBotOutboundWebhookID(%q) succeeded, want error", invalid)
		}
	}
}
