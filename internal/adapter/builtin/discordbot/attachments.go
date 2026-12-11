package discordbot

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// InboundAttachment describes one file attached to an inbound Discord message.
type InboundAttachment struct {
	ID          string // Discord attachment ID
	URL         string // Discord CDN URL (expires ~24h)
	Filename    string // Original filename as uploaded
	ContentType string // MIME type reported by Discord
	Size        int64  // Reported size in bytes
}

// AttachmentConfig carries the resolved, safe download configuration into the
// adapter. It mirrors orchestrator.AttachmentConfig values already validated
// by the caller; the adapter never re-reads config files.
type AttachmentConfig struct {
	Enabled      bool
	MaxBytes     int64   // hard per-file cap; 0 = 8 MiB
	InboxDir     string  // base inbox; per-channel subdir created inside
	ContentTypes []string // extra allowlisted content types beyond defaults
}

const (
	// AttachmentEventSubject is the NATS subject for saved inbound attachments.
	AttachmentEventSubject = "prism.discord.attachment.received"

	// attachmentHTTPTimeout bounds per-file CDN downloads.
	attachmentHTTPTimeout = 30 * time.Second
)

// DefaultAttachmentMaxBytes is the per-file cap when unset.
const DefaultAttachmentMaxBytes int64 = 8 << 20 // 8 MiB

// defaultAttachmentAllowlist lists content types safe to persist by default.
// Executables and archives are intentionally absent and cannot be allowlisted
// by config (fail-closed).
var defaultAttachmentAllowlist = map[string]bool{
	"text/markdown":     true,
	"text/plain":        true,
	"application/json":  true,
	"text/yaml":         true,
	"text/x-yaml":       true,
	"application/yaml":  true,
}

// deniedAttachmentPrefixes are content-type prefixes never persisted, even if
// an extra config entry tries to allow them.
var deniedAttachmentPrefixes = []string{
	"application/x-executable", "application/x-msdownload", "application/x-msi",
	"application/x-sh", "application/x-bat", "application/x-dosexec",
	"application/java-archive", "application/vnd.microsoft.portable-executable",
	"application/zip", "application/x-gzip", "application/x-tar", "application/x-7z-compressed",
	"application/x-rar-compressed", "application/vnd.rar",
}

// AttachmentSaved is the result of downloading one attachment to the inbox.
type AttachmentSaved struct {
	ChannelID   string
	UserID      string
	MessageID   string
	Filename    string // original Discord filename
	SavedPath   string // absolute path on disk
	Size        int64
	ContentType string
}

// ErrAttachmentRejected marks a rejected attachment (too large, denied type).
var ErrAttachmentRejected = errors.New("attachment rejected")

// AttachmentSink is notified for each successfully saved attachment so the
// host can emit events / react. Called synchronously on the message goroutine.
type AttachmentSink func(AttachmentSaved)

// maxBytesOrDefault resolves the configured cap.
func (c AttachmentConfig) maxBytesOrDefault() int64 {
	if c.MaxBytes > 0 {
		return c.MaxBytes
	}
	return DefaultAttachmentMaxBytes
}

// contentTypeAllowed applies the allowlist: defaults, plus extras from config,
// minus anything matching a denied prefix. Unknown/empty types are denied.
func (c AttachmentConfig) contentTypeAllowed(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if ct == "" {
		return false
	}
	if base, _, err := mime.ParseMediaType(ct); err == nil {
		ct = base
	}
	for _, p := range deniedAttachmentPrefixes {
		if strings.HasPrefix(ct, p) {
			return false
		}
	}
	if defaultAttachmentAllowlist[ct] {
		return true
	}
	if strings.HasPrefix(ct, "image/") {
		return true
	}
	for _, extra := range c.ContentTypes {
		if strings.EqualFold(strings.TrimSpace(extra), ct) {
			return true
		}
	}
	return false
}

// sanitizeFilename strips any path separators/parent refs from a Discord
// filename and suffixes a counter on collision inside dir.
func sanitizeFilename(dir, name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		name = "attachment.bin"
	}
	if len(name) > 128 {
		name = name[len(name)-128:] // keep the extension tail
	}
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return path
	}
	base := name
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(cand); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
}

// downloadAttachments processes the attachments of one inbound message.
// Download failures/rejections are logged and skipped; the message text is
// always still dispatched with whatever Attachment records fit. Returns
// saved results and an updated note for the message content (nil if unchanged).
func (b *BotAdapter) downloadAttachments(inbound *InboundMessage, atts []InboundAttachment, cfg AttachmentConfig) []AttachmentSaved {
	if !cfg.Enabled || len(atts) == 0 {
		return nil
	}
	dir := filepath.Join(cfg.InboxDir, inbound.ChannelID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		log.Printf("[ATTACH] inbox create failed: %v", err)
		return nil
	}
	client := &http.Client{Timeout: attachmentHTTPTimeout}
	var saved []AttachmentSaved
	max := cfg.maxBytesOrDefault()
	for _, att := range atts {
		size := att.Size
		if size > max {
			log.Printf("[ATTACH] rejected %q: %d bytes > cap %d", att.Filename, size, max)
			continue
		}
		if !cfg.contentTypeAllowed(att.ContentType) {
			log.Printf("[ATTACH] rejected %q: content type %q not allowed", att.Filename, att.ContentType)
			continue
		}
		resp, err := client.Get(att.URL)
		if err != nil {
			log.Printf("[ATTACH] download %q failed: %v", att.Filename, err)
			continue
		}
		// Honor the cap even when ContentLength is unknown.
		if resp.ContentLength > max {
			log.Printf("[ATTACH] rejected %q: stream %d bytes > cap %d", att.Filename, resp.ContentLength, max)
			resp.Body.Close()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			log.Printf("[ATTACH] download %q: HTTP %d", att.Filename, resp.StatusCode)
			resp.Body.Close()
			continue
		}
		dst := sanitizeFilename(dir, att.Filename)
		f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
		if err != nil {
			log.Printf("[ATTACH] create %s failed: %v", dst, err)
			resp.Body.Close()
			continue
		}
		n, err := io.Copy(f, io.LimitReader(resp.Body, max+1))
		closeErr := f.Close()
		resp.Body.Close()
		if err != nil || closeErr != nil {
			log.Printf("[ATTACH] write %s failed (read=%d err=%v close=%v) — removing partial", dst, n, err, closeErr)
			os.Remove(dst)
			continue
		}
		if n > max {
			log.Printf("[ATTACH] rejected %q: wrote %d > cap %d (removed)", att.Filename, n, max)
			os.Remove(dst)
			continue
		}
		log.Printf("[ATTACH] saved %s (%d bytes, %s) from %s in channel %s", dst, n, att.ContentType, inbound.UserID, inbound.ChannelID)
		saved = append(saved, AttachmentSaved{
			ChannelID:   inbound.ChannelID,
			UserID:      inbound.UserID,
			MessageID:   inbound.MessageID,
			Filename:    att.Filename,
			SavedPath:   dst,
			Size:        n,
			ContentType: att.ContentType,
		})
	}
	return saved
}
