package discordbot

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContentTypeAllowedDefaults(t *testing.T) {
	cfg := AttachmentConfig{}
	allowed := []string{"text/markdown", "text/plain", "application/json", "image/png", "image/jpeg"}
	for _, ct := range allowed {
		if !cfg.contentTypeAllowed(ct) {
			t.Fatalf("expected %q allowed by defaults", ct)
		}
	}
	denied := []string{"", "application/zip", "application/x-executable", "application/octet-stream", "application/pdf"}
	for _, ct := range denied {
		if cfg.contentTypeAllowed(ct) {
			t.Fatalf("expected %q denied by defaults", ct)
		}
	}
}

func TestContentTypeAllowedExtraAndDeniedPrefix(t *testing.T) {
	cfg := AttachmentConfig{ContentTypes: []string{"application/pdf"}}
	if !cfg.contentTypeAllowed("application/pdf") {
		t.Fatal("expected extra allowlist to permit application/pdf")
	}
	// Denial prefixes win over config extras: zip cannot be sneaked in.
	if (AttachmentConfig{ContentTypes: []string{"application/zip"}}).contentTypeAllowed("application/zip") {
		t.Fatal("denied prefix must outrank config extras")
	}
}

func TestSanitizeFilenameTraversalAndCollisions(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"../../etc/passwd": "passwd",
		"a/b/c.md":         "c.md",
		"..\\evil.txt":     "evil.txt",
		"":                 "attachment.bin",
		"..":               "attachment.bin",
	}
	for in, wantSuffix := range cases {
		got := sanitizeFilename(dir, in)
		if !strings.HasSuffix(got, wantSuffix) && filepath.Base(got) != wantSuffix {
			t.Fatalf("sanitizeFilename(%q) = %q, want base %q", in, got, wantSuffix)
		}
		if filepath.Dir(got) != dir {
			t.Fatalf("sanitizeFilename(%q) escaped inbox dir: %q", in, got)
		}
	}
	// Collision suffixing
	first := sanitizeFilename(dir, "doc.md")
	if err := os.WriteFile(first, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	second := sanitizeFilename(dir, "doc.md")
	if second == first {
		t.Fatal("expected collision-suffixed path")
	}
	if filepath.Base(second) != "doc-1.md" {
		t.Fatalf("expected doc-1.md, got %q", filepath.Base(second))
	}
}

func TestDownloadAttachmentsDisabledIsNoop(t *testing.T) {
	b := &BotAdapter{}
	dir := t.TempDir()
	in := &InboundMessage{ChannelID: "ch1", UserID: "u1", MessageID: "m1"}
	atts := []InboundAttachment{{ID: "a1", URL: "http://127.0.0.1:1/x", Filename: "x.txt", ContentType: "text/plain", Size: 10}}
	saved := b.downloadAttachments(in, atts, AttachmentConfig{Enabled: false, InboxDir: dir})
	if len(saved) != 0 {
		t.Fatalf("disabled config must not download, got %d", len(saved))
	}
	if _, err := os.Stat(filepath.Join(dir, "ch1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("disabled config must not create inbox dirs")
	}
}

func TestDownloadAttachmentsSavesAndRejects(t *testing.T) {
	body := "hello attachment"
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotPath != "" {
			// second fetch (the oversized case) still served
		}
		gotPath = r.URL.Path
		w.Write([]byte(body))
	}))
	defer srv.Close()

	dir := t.TempDir()
	cfg := AttachmentConfig{Enabled: true, MaxBytes: 100, InboxDir: dir}
	atts := []InboundAttachment{
		{ID: "a1", URL: srv.URL + "/ok.txt", Filename: "notes.md", ContentType: "text/markdown", Size: int64(len(body))},
		{ID: "a2", URL: srv.URL + "/too-big", Filename: "big.md", ContentType: "text/markdown", Size: 101},
		{ID: "a3", URL: srv.URL + "/nope.exe", Filename: "evil.exe", ContentType: "application/x-msdownload", Size: 10},
		{ID: "a4", URL: srv.URL + "/nope.bin", Filename: "mystery.bin", ContentType: "application/octet-stream", Size: 10},
	}
	in := &InboundMessage{ChannelID: "ch1", UserID: "u1", MessageID: "m1"}
	saved := b2download(t, cfg, in, atts)

	if len(saved) != 1 {
		t.Fatalf("expected exactly 1 saved attachment, got %d", len(saved))
	}
	if saved[0].Filename != "notes.md" {
		t.Fatalf("wrong attachment saved: %+v", saved[0])
	}
	data, err := os.ReadFile(saved[0].SavedPath)
	if err != nil {
		t.Fatalf("saved file unreadable: %v", err)
	}
	if string(data) != body {
		t.Fatalf("content mismatch: %q", data)
	}
	if want := filepath.Join(dir, "ch1"); filepath.Dir(saved[0].SavedPath) != want {
		t.Fatalf("expected per-channel subdir %s, got %s", want, filepath.Dir(saved[0].SavedPath))
	}
	// Oversize rejection must not leave partial files behind.
	entries, _ := os.ReadDir(filepath.Join(dir, "ch1"))
	if len(entries) != 1 {
		t.Fatalf("expected only the ok file on disk, found %d entries", len(entries))
	}
}

func TestDownloadAttachmentsOversizedStreamRemoved(t *testing.T) {
	// Server lies: ContentLength unknown; body exceeds cap.
	big := strings.Repeat("x", 300)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "-1")
		w.Write([]byte(big))
	}))
	defer srv.Close()

	dir := t.TempDir()
	cfg := AttachmentConfig{Enabled: true, MaxBytes: 100, InboxDir: dir}
	in := &InboundMessage{ChannelID: "c", UserID: "u", MessageID: "m"}
	atts := []InboundAttachment{{URL: srv.URL, Filename: "flood.md", ContentType: "text/markdown", Size: int64(len(big))}}
	saved := b2download(t, cfg, in, atts)
	if len(saved) != 0 {
		t.Fatalf("expected oversized stream to be rejected, got %+v", saved)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "c"))
	if len(entries) != 0 {
		t.Fatalf("partial file left behind: %d entries", len(entries))
	}
}

func b2download(t *testing.T, cfg AttachmentConfig, in *InboundMessage, atts []InboundAttachment) []AttachmentSaved {
	t.Helper()
	b := &BotAdapter{}
	return b.downloadAttachments(in, atts, cfg)
}
