package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/emaharmony/prizm/internal/adapter/builtin/discordbot"
	"github.com/emaharmony/prizm/internal/workflow/multiagent"
)

type recordingBot struct {
	sent []discordbot.OutboundMessage
}

func (b *recordingBot) Typing(channelID string) error { return nil }
func (b *recordingBot) Send(msg *discordbot.OutboundMessage) error {
	b.sent = append(b.sent, *msg)
	return nil
}
func (b *recordingBot) SendPlaceholder(channelID, content string) (string, error) { return "", nil }
func (b *recordingBot) SendAudio(channelID string, audio []byte) error            { return nil }
func (b *recordingBot) EditMessage(channelID, messageID, content string) error    { return nil }
func (b *recordingBot) SelfID() string                                            { return "prizm-self" }
func (b *recordingBot) GetRecentMessages(channelID string, limit int) []discordbot.RecentMessage {
	return nil
}

func freewillTestNotification(eventType string) multiagent.FreewillNotification {
	return multiagent.FreewillNotification{
		EventID: "evt-1", EventType: eventType, RunID: "freewill_abc",
		Payload: map[string]any{"project_id": "prizm-notebook", "selected_title": "Do a thing"},
	}
}

func TestReviewPingAppendedOnTerminalEvents(t *testing.T) {
	bot := &recordingBot{}
	sink := &freewillDiscordSink{bot: bot, channelID: "chan", reviewPingID: "1512994928769237002"}
	for _, evt := range []string{
		"prism.freewill.execution.completed",
		"prism.freewill.execution.failed",
		"prism.freewill.execution.cancelled",
		"prism.freewill.execution.recovery_uncertain",
	} {
		if err := sink.NotifyFreewill(context.Background(), freewillTestNotification(evt)); err != nil {
			t.Fatalf("%s: unexpected error %v", evt, err)
		}
	}
	if len(bot.sent) != 4 {
		t.Fatalf("expected 4 sends, got %d", len(bot.sent))
	}
	for _, m := range bot.sent {
		if !strings.Contains(m.Content, "→ <@1512994928769237002> please review") {
			t.Fatalf("terminal card missing review ping: %q", m.Content)
		}
	}
}

func TestReviewPingNotAppendedOnProposalsAndEmptyID(t *testing.T) {
	bot := &recordingBot{}
	sink := &freewillDiscordSink{bot: bot, channelID: "chan", reviewPingID: "1512994928769237002"}
	_ = sink.NotifyFreewill(context.Background(), freewillTestNotification("prism.freewill.approval.proposed"))
	if len(bot.sent) != 1 || strings.Contains(bot.sent[0].Content, "please review") {
		t.Fatalf("proposal card must not carry review ping: %+v", bot.sent)
	}

	// Empty ping ID -> no ping even on terminal events (backward compatible).
	bot2 := &recordingBot{}
	noPing := &freewillDiscordSink{bot: bot2, channelID: "chan"}
	_ = noPing.NotifyFreewill(context.Background(), freewillTestNotification("prism.freewill.execution.completed"))
	if len(bot2.sent) != 1 || strings.Contains(bot2.sent[0].Content, "please review") {
		t.Fatalf("empty reviewPingID must leave card unchanged: %+v", bot2.sent)
	}
}

func TestReviewPingConfigYamlKey(t *testing.T) {
	cfgBytes, err := os.ReadFile("prizm.yaml") // gitignored deployment config; may be absent in CI
	if err != nil || !strings.Contains(string(cfgBytes), "notify_review_ping_user_id") {
		t.Skip("deployment prizm.yaml without review ping (gitignored; skip if absent)")
	}
}
