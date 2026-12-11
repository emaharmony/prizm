package main

import (
	"log"
	"path/filepath"

	"github.com/emaharmony/prizm/internal/adapter/builtin/discordbot"
	"github.com/emaharmony/prizm/internal/orchestrator"
	"github.com/emaharmony/prizm/internal/workflow/v2"
	"github.com/nats-io/nats.go"
)

// applyDiscordAttachmentConfig resolves the channel's attachment config from
// prizm.yaml and arms the bot adapter: download config plus a NATS-backed sink
// that publishes prism.discord.attachment.received for every saved file.
// Disabled (zero) config stays fail-closed: metadata only, no disk writes.
func applyDiscordAttachmentConfig(bot *discordbot.BotAdapter, ch orchestrator.ChannelConfig, cfg *orchestrator.Config, natsConn *nats.Conn) {
	ac := ch.Attachments
	if !ac.Enabled {
		return
	}

	resolved := discordbot.AttachmentConfig{
		Enabled:      true,
		MaxBytes:     ac.MaxBytes,
		ContentTypes: ac.ContentTypes,
	}
	if resolved.MaxBytes <= 0 {
		resolved.MaxBytes = discordbot.DefaultAttachmentMaxBytes
	}
	if ac.InboxDir != "" {
		resolved.InboxDir = ac.InboxDir
	} else if cfg != nil && cfg.Prizm.DataDir != "" {
		resolved.InboxDir = filepath.Join(cfg.Prizm.DataDir, "inbox")
	} else {
		resolved.InboxDir = filepath.Join("data", "inbox")
	}

	bot.SetAttachmentConfig(resolved)
	log.Printf("[ATTACH] ingestion enabled (cap %d bytes, inbox %s)", resolved.MaxBytes, resolved.InboxDir)

	if natsConn == nil {
		log.Printf("[ATTACH] no NATS connection; attachment events will not be published")
		return
	}
	pub := v2.NewNATSPublisherFromConn(natsConn)
	bot.SetAttachmentSink(func(saved discordbot.AttachmentSaved) {
		payload := map[string]any{
			"channel_id":   saved.ChannelID,
			"user_id":      saved.UserID,
			"message_id":   saved.MessageID,
			"filename":     saved.Filename,
			"saved_path":   saved.SavedPath,
			"size":         saved.Size,
			"content_type": saved.ContentType,
		}
		if err := pub.PublishEvent(discordbot.AttachmentEventSubject, "attachment.received", payload); err != nil {
			log.Printf("[ATTACH] event publish failed: %v", err)
		}
	})
}
