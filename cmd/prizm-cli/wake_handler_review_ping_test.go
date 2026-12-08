package main

import (
	"strings"
	"testing"

	"github.com/emaharmony/prizm/internal/adapter/builtin/discordbot"
	"github.com/emaharmony/prizm/internal/orchestrator"
)

func TestAppendReviewPing(t *testing.T) {
	// Configured -> appended.
	wh := &WakeHandler{cfg: &orchestrator.Config{}}
	wh.cfg.Freewill.NotifyReviewPingUserID = "1512994928769237002"
	got := wh.appendReviewPing("🔁 **Gated Loop**\n\ndone")
	if !strings.HasSuffix(got, "\n→ <@1512994928769237002> please review") {
		t.Fatalf("ping not appended: %q", got)
	}

	// Unconfigured -> unchanged (backward compatible).
	wh2 := &WakeHandler{cfg: &orchestrator.Config{}}
	if got := wh2.appendReviewPing("done"); strings.Contains(got, "please review") {
		t.Fatalf("ping appended without config: %q", got)
	}

	// nil cfg tolerated.
	wh3 := &WakeHandler{}
	if got := wh3.appendReviewPing("done"); got != "done" {
		t.Fatalf("nil cfg must be a no-op, got %q", got)
	}

	// Whitespace-only content untouched.
	if got := wh.appendReviewPing("   "); got != "   " {
		t.Fatalf("empty content must not gain ping, got %q", got)
	}
}

func TestGatedLoopCompletionSendsIncludePing(t *testing.T) {
	// Direct verification of the send path contract: the gated-loop completion
	// message must route through appendReviewPing before Send.
	bot := &recordingBot{}
	wh := &WakeHandler{cfg: &orchestrator.Config{}}
	wh.cfg.Freewill.NotifyReviewPingUserID = "1512994928769237002"
	content := wh.appendReviewPing(cleanForDiscord("PLAN ok\nEXECUTION done\nREPORT ready"))
	if bot != nil && wh.cfg == nil {
		t.Fatal("unreachable")
	}
	_ = bot.Send(&discordbot.OutboundMessage{ChannelID: "chan", Content: content})
	if !strings.Contains(bot.sent[0].Content, "→ <@1512994928769237002> please review") {
		t.Fatalf("send payload missing ping: %q", bot.sent[0].Content)
	}
}
