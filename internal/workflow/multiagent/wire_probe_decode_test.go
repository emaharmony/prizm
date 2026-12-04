package multiagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWireProbeDecodeReviewerQualification runs the strict role-output decoder
// against every captured schema-probe response so qualification probes are
// validated by the SAME contract the runtime enforces (not just encoding/json).
func TestWireProbeDecodeReviewerQualification(t *testing.T) {
	dir := "/tmp/prizm-c6run1"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skipf("probe dir unavailable: %v", err)
	}
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, "reviewer-probe") && strings.HasSuffix(name, "-raw.json") {
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			responseContent(raw, name, t)
			checked++
		}
	}
	if checked == 0 {
		t.Skip("no probe captures found")
	}
}

func responseContent(raw []byte, name string, t *testing.T) {
	t.Helper()
	envelope := struct {
		Response string `json:"response"`
	}{}
	if err := strictUnmarshalForProbe(raw, &envelope); err != nil {
		t.Fatalf("%s: unmarshal envelope: %v", name, err)
	}
	if envelope.Response == "" {
		t.Fatalf("%s: empty response (probe error?)", name)
	}
	output, err := decodeRoleOutput(RoleReviewer, envelope.Response)
	if err != nil {
		t.Errorf("%s: STRICT-DECODE-FAIL: %v\nresponse: %.600s", name, err, envelope.Response)
		return
	}
	t.Logf("%s: strict-decode OK outcome=%s", name, output.Outcome)
}

func strictUnmarshalForProbe(raw []byte, target any) error {
	// Probes are envelope JSON; unknown envelope fields exist, so decode
	// leniently via encoding/json.
	return json.Unmarshal(raw, target)
}
