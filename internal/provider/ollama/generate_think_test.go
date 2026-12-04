package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emaharmony/prizm/internal/provider"
)

// TestGenerateReasoningEffortWire verifies the R9 reasoning-effort contract at
// the request boundary: named efforts travel as string think on /api/generate,
// empty effort preserves the historical think:false default exactly.
func TestGenerateReasoningEffortWire(t *testing.T) {
	cases := []struct {
		name      string
		effort    string
		wantThink any // nil = key must be absent
	}{
		{name: "low", effort: "low", wantThink: "low"},
		{name: "max", effort: "max", wantThink: "max"},
		{name: "default-empty", effort: "", wantThink: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotThink any
			gotThinkPresent := false
			var sawBody bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatalf("decode request: %v", err)
				}
				gotThink, sawBody = body["think"], true
				_, gotThinkPresent = body["think"]
				_ = json.NewEncoder(w).Encode(map[string]any{
					"response": "ok", "model": "m", "done": true,
					"prompt_eval_count": 1, "eval_count": 1,
				})
			}))
			defer srv.Close()

			p := New(srv.URL)
			resp, err := p.Generate(context.Background(), provider.GenerateRequest{
				Model: "glm-5.3-flash:cloud", Prompt: "hi", ReasoningEffort: tc.effort,
			})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			_ = resp
			if !sawBody {
				t.Fatal("provider never Posted the generate body")
			}
			if tc.wantThink == nil {
				if gotThinkPresent {
					t.Errorf("think key present, want absent")
				}
				return
			}
			if gotThink != tc.wantThink {
				t.Errorf("think = %v (%T), want %v (%T)", gotThink, gotThink, tc.wantThink, tc.wantThink)
			}
		})
	}
}
