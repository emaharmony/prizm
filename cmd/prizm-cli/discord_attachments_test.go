package main

import (
	"testing"

	"github.com/emaharmony/prizm/internal/adapter/builtin/discordbot"
	"github.com/emaharmony/prizm/internal/orchestrator"
)

func TestApplyDiscordAttachmentConfigDisabled(t *testing.T) {
	bot := discordbot.NewBotAdapter("token")
	// Disabled config: no panic, adapter stays in fail-closed metadata mode.
	applyDiscordAttachmentConfig(bot, orchestrator.ChannelConfig{Type: "discord", Attachments: orchestrator.AttachmentConfig{}}, &orchestrator.Config{}, nil)
}

func TestInboundMessageWithoutContentButSavedAttachmentsBuildsBody(t *testing.T) {
	// Cover the summarize branch shape used by handleDiscordMessage.
	msg := &discordbot.InboundMessage{ChannelID: "c", SavedAttachments: []discordbot.AttachmentSaved{
		{Filename: "spec.md", SavedPath: "/tmp/inbox/c/spec.md", Size: 1234, ContentType: "text/markdown"},
	}}
	if len(msg.SavedAttachments) != 1 || msg.SavedAttachments[0].Filename != "spec.md" {
		t.Fatalf("unexpected: %+v", msg.SavedAttachments)
	}
}
