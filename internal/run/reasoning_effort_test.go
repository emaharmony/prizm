package run

import "testing"

func TestValidateReasoningEffort(t *testing.T) {
	cases := []struct {
		model   string
		request string
		wantErr bool
	}{
		{model: "glm-5.3-flash:cloud", request: "", wantErr: false}, // default passthrough
		{model: "glm-5.3-flash:cloud", request: "low", wantErr: false},
		{model: "glm-5.3-flash:cloud", request: "high", wantErr: false},
		{model: "glm-5.3-flash:cloud", request: "max", wantErr: false},
		{model: "glm-5.3-flash:cloud", request: "medium", wantErr: true},
		{model: "GLM-5.3-FLASH:CLOUD", request: "MAX", wantErr: true}, // exact-case contract, mirrors chat.go
		{model: "glm-5.3:cloud", request: "bogus", wantErr: true},
		{model: "kimi-k2.6:cloud", request: "high", wantErr: false},
		{model: "kimi-k2.6:cloud", request: "", wantErr: false},
		{model: "kimi-k2.6:cloud", request: "true", wantErr: true}, // boolean not a named level
		{model: "glm-5.2:cloud", request: "high", wantErr: false},
	}
	for _, tc := range cases {
		err := ValidateReasoningEffort(tc.model, tc.request)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateReasoningEffort(%q, %q) err=%v wantErr=%v", tc.model, tc.request, err, tc.wantErr)
		}
	}
}

func TestResolveReasoningEffort(t *testing.T) {
	if got := resolveReasoningEffort("glm-5.3-flash:cloud", ""); got != "" {
		t.Errorf("empty request should resolve empty, got %q", got)
	}
	if got := resolveReasoningEffort("glm-5.3-flash:cloud", "max"); got != "max" {
		t.Errorf("glm max should pass through, got %q", got)
	}
	if got := resolveReasoningEffort("kimi-k2.6:cloud", "high"); got != "high" {
		t.Errorf("passthrough model should keep effort, got %q", got)
	}
	if got := resolveReasoningEffort("glm-5.3-flash:cloud", "medium"); got != "invalid:medium" {
		t.Errorf("glm unsupported should surface invalid marker, got %q", got)
	}
}
