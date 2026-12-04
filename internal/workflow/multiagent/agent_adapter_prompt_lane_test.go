package multiagent

import (
	"strings"
	"testing"
)

func TestDeveloperPromptTeachesIntentFormWhenLaneOn(t *testing.T) {
	request := RoleRunRequest{
		Run: RunView{CurrentRole: RoleDeveloper, Visit: 1, Task: TaskReference{ID: "t1"}},
	}
	prompt, err := buildRolePromptForProposalTool(request, "apply_patch_proposal")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompt, "unified diff in patch") {
		t.Fatalf("legacy contract must remain the default: %q", prompt)
	}
	if strings.Contains(prompt, `"replace": <new text>`) {
		t.Fatalf("lane-off prompt must not teach the intent form")
	}
	t.Setenv("PRIZM_SUBAGENT_NATIVE_EDIT", "1")
	prompt2, err := buildRolePromptForProposalTool(request, "apply_patch_proposal")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompt2, `"replace": <new text>`) || !strings.Contains(prompt2, "edits") {
		t.Fatalf("lane-on prompt must teach the structured intent form: %q", prompt2)
	}
	if strings.Contains(prompt2, "unified diff in patch") {
		t.Fatalf("lane-on prompt must not teach the diff protocol (protocol-selection defect): %q", prompt2)
	}
}
