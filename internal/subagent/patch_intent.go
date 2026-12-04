package subagent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/emaharmony/prizm/internal/gitx"
	"github.com/emaharmony/prizm/internal/safety"
)

// MaxSingleNewFileBytes bounds the provider-owned content accepted by the
// host-side intent adapter. The resulting patch is still validated by the
// canonical apply_patch_proposal tool before approval is requested.
const MaxSingleNewFileBytes = 64 * 1024

// NormalizeApplyPatchInput preserves the canonical patch envelope and maps a
// narrowly scoped provider intent (path + content) to a host-created patch.
// The provider cannot choose the base SHA, overwrite an existing path, or add
// authority fields. This adapter is deliberately before policy/tool execution;
// the normal proposal validator remains the only authority for the patch.
func NormalizeApplyPatchInput(ctx context.Context, workspace string, input map[string]any) (map[string]any, error) {
	if hasKey(input, "patch") || hasKey(input, "base_sha") {
		if len(input) != 2 || !hasKey(input, "patch") || !hasKey(input, "base_sha") {
			return nil, fmt.Errorf("apply_patch_proposal requires exactly patch and base_sha, or path and content")
		}
		patch, patchOK := input["patch"].(string)
		base, baseOK := input["base_sha"].(string)
		if !patchOK || strings.TrimSpace(patch) == "" || !baseOK || strings.TrimSpace(base) == "" {
			return nil, fmt.Errorf("canonical patch intent requires non-empty string patch and base_sha")
		}
		return input, nil
	}
	if len(input) != 2 || !hasKey(input, "path") || !hasKey(input, "content") {
		return nil, fmt.Errorf("apply_patch_proposal intent requires exactly path and content")
	}
	pathValue, ok := input["path"].(string)
	if !ok || strings.TrimSpace(pathValue) == "" {
		return nil, fmt.Errorf("new-file intent path must be a non-empty relative string")
	}
	content, ok := input["content"].(string)
	if !ok || content == "" {
		return nil, fmt.Errorf("new-file intent content must be a non-empty string")
	}
	if len([]byte(content)) > MaxSingleNewFileBytes {
		return nil, fmt.Errorf("new-file intent content exceeds %d bytes", MaxSingleNewFileBytes)
	}
	for _, r := range content {
		if r == 0 || (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') {
			return nil, fmt.Errorf("new-file intent content contains unsupported control characters")
		}
	}
	clean, err := safeNewFilePath(workspace, pathValue)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(clean))); err == nil {
		return nil, fmt.Errorf("new-file intent cannot overwrite existing path %q", clean)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("new-file intent path check failed: %w", err)
	}
	base, err := gitx.CurrentSHA(ctx, workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve trusted patch base: %w", err)
	}
	return map[string]any{"patch": newFilePatch(clean, content), "base_sha": base}, nil
}

func hasKey(input map[string]any, key string) bool { _, ok := input[key]; return ok }

func safeNewFilePath(workspace, raw string) (string, error) {
	for _, r := range raw {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("new-file intent path contains control characters")
		}
	}
	if filepath.IsAbs(raw) || strings.ContainsAny(raw, `\\:`) {
		return "", fmt.Errorf("new-file intent path must be workspace-relative")
	}
	clean := filepath.ToSlash(filepath.Clean(raw))
	if clean == "." || clean == "" || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("new-file intent path escapes workspace")
	}
	first := strings.Split(clean, "/")[0]
	if strings.EqualFold(first, ".git") || strings.EqualFold(first, ".gitmodules") || strings.EqualFold(first, ".prizm") {
		return "", fmt.Errorf("new-file intent path targets protected repository metadata")
	}
	absolute := filepath.Join(workspace, filepath.FromSlash(clean))
	if _, err := safety.ResolveAndContainMulti([]string{workspace}, absolute); err != nil {
		return "", fmt.Errorf("new-file intent path is outside workspace: %w", err)
	}
	for parent := filepath.Dir(absolute); ; parent = filepath.Dir(parent) {
		info, err := os.Lstat(parent)
		if err != nil {
			return "", fmt.Errorf("new-file intent parent check failed: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("new-file intent parent cannot be a symlink")
		}
		if filepath.Clean(parent) == filepath.Clean(workspace) {
			break
		}
		next := filepath.Dir(parent)
		if next == parent {
			return "", fmt.Errorf("new-file intent parent escaped workspace")
		}
	}
	return clean, nil
}

func newFilePatch(path, content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\nnew file mode 100644\n--- /dev/null\n+++ b/%s\n@@ -0,0 +%d @@\n", path, path, path, len(lines))
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// EditIntent limits for the native-edit lane (Batch 11): bounded payloads,
// no shell, no authority fields. The resulting patch still passes the
// canonical apply_patch_proposal validator before approval is requested.
const (
	MaxEditOpsPerIntent = 64
	MaxEditPayloadBytes = 256 * 1024
	MaxEditFileBytes    = 64 * 1024
)

// NormalizeEditIntentInput maps a structured native-edit intent
// {path, edits:[{find, replace}]} to a canonical patch envelope the existing
// apply_patch_proposal executor can validate and apply. The model authors no
// unified diff: line offsets, headers and context are derived host-side from
// the CURRENT file content. Semantics:
//   - `find` must occur EXACTLY ONCE in the current file (else ambiguous or
//     not-found; both are correctable, no mutation happens).
//   - edits are validated ATOMICALLY against a snapshot; any rejection means
//     the whole intent is rejected.
//   - overlapping/adjacent-overlap edits are rejected.
//   - `replace` may be empty (pure deletion); file may not become empty
//     unless it already was (new content must be non-empty).
//   - unknown fields, control chars, path escapes, symlinks, protected
//     prefixes and oversized payloads are rejected exactly like new-file intents.
func NormalizeEditIntentInput(ctx context.Context, workspace string, input map[string]any) (map[string]any, error) {
	if len(input) != 2 || !hasKey(input, "path") || !hasKey(input, "edits") {
		return nil, fmt.Errorf("edit intent requires exactly path and edits")
	}
	pathValue, ok := input["path"].(string)
	if !ok || strings.TrimSpace(pathValue) == "" {
		return nil, fmt.Errorf("edit intent path must be a non-empty relative string")
	}
	rawEdits, ok := input["edits"].([]any)
	if !ok || len(rawEdits) == 0 || len(rawEdits) > MaxEditOpsPerIntent {
		return nil, fmt.Errorf("edit intent requires 1..%d edits", MaxEditOpsPerIntent)
	}
	clean, err := safeNewFilePath(workspace, pathValue) // same guards as new-file
	if err != nil {
		return nil, err
	}
	absolute := filepath.Join(workspace, filepath.FromSlash(clean))
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("edit intent target %q does not exist (use path/content for new files): %w", clean, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("edit intent target %q is a directory", clean)
	}
	if info.Size() > MaxEditFileBytes {
		return nil, fmt.Errorf("edit intent target exceeds %d bytes", MaxEditFileBytes)
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return nil, fmt.Errorf("read edit target: %w", err)
	}
	if len(raw) > MaxEditPayloadBytes {
		return nil, fmt.Errorf("edit target exceeds payload bound")
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")

	type editOp struct{ find, replace string }
	edits := make([]editOp, 0, len(rawEdits))
	totalFind, totalReplace := 0, 0
	for i, e := range rawEdits {
		em, ok := e.(map[string]any)
		if !ok || len(em) != 2 || !hasKey(em, "find") || !hasKey(em, "replace") {
			return nil, fmt.Errorf("edit %d requires exactly find and replace", i+1)
		}
		find, ok := em["find"].(string)
		if !ok || find == "" {
			return nil, fmt.Errorf("edit %d find must be a non-empty string", i+1)
		}
		replace, ok := em["replace"].(string)
		if !ok {
			return nil, fmt.Errorf("edit %d replace must be a string", i+1)
		}
		for _, s := range []string{find, replace} {
			for _, r := range s {
				if r == 0 || (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') {
					return nil, fmt.Errorf("edit %d contains unsupported control characters", i+1)
				}
			}
		}
		findRunes, replaceRunes := len([]rune(find)), len([]rune(replace))
		if findRunes > MaxEditPayloadBytes || replaceRunes > MaxEditPayloadBytes {
			return nil, fmt.Errorf("edit %d exceeds payload bound", i+1)
		}
		totalFind += findRunes
		totalReplace += replaceRunes
		edits = append(edits, editOp{find: find, replace: replace})
	}
	if totalFind+totalReplace > MaxEditPayloadBytes {
		return nil, fmt.Errorf("edit intent exceeds payload bound")
	}

	// Atomic validation: apply each op to a working copy with occupancy
	// tracking so overlapping matches are rejected before anything derives.
	lines := strings.Split(content, "\n")
	occupied := make([]bool, len(lines))
	for i, op := range edits {
		idx := strings.Index(content, op.find)
		if idx < 0 {
			return nil, fmt.Errorf("edit %d: find text not present in %q", i+1, clean)
		}
		if strings.Contains(content[idx+len(op.find):], op.find) {
			return nil, fmt.Errorf("edit %d: find text is ambiguous (appears more than once) in %q", i+1, clean)
		}
		// occupancy by line span of the match
		startLine := strings.Count(content[:idx], "\n")
		endLine := startLine + strings.Count(op.find, "\n")
		for l := startLine; l <= endLine; l++ {
			if l < 0 || l >= len(lines) {
				break
			}
			if occupied[l] {
				return nil, fmt.Errorf("edit %d: overlaps an earlier edit", i+1)
			}
			occupied[l] = true
		}
		content = content[:idx] + op.replace + content[idx+len(op.find):]
	}
	if strings.TrimSpace(content) == "" && strings.TrimSpace(string(raw)) != "" {
		return nil, fmt.Errorf("edit intent would empty the file")
	}
	if content == strings.ReplaceAll(string(raw), "\r\n", "\n") {
		return nil, fmt.Errorf("edit intent is a no-op (replacement equals original)")
	}
	if len([]byte(content)) > MaxSingleNewFileBytes {
		return nil, fmt.Errorf("edited content exceeds %d bytes", MaxSingleNewFileBytes)
	}

	base, err := gitx.CurrentSHA(ctx, workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve trusted patch base: %w", err)
	}
	patch := replacementPatch(clean, string(raw), content)
	return map[string]any{"patch": patch, "base_sha": base}, nil
}

// replacementPatch derives a canonical unified diff between the current file
// content and the edited content. Line-based, deterministic: common prefix
// and suffix lines become context; the differing middle becomes one hunk.
func replacementPatch(path, oldContent, newContent string) string {
	oldLines := strings.Split(strings.ReplaceAll(oldContent, "\r\n", "\n"), "\n")
	newLines := strings.Split(strings.ReplaceAll(newContent, "\r\n", "\n"), "\n")
	if n := len(oldLines); n > 0 && oldLines[n-1] == "" {
		oldLines = oldLines[:n-1]
	}
	if n := len(newLines); n > 0 && newLines[n-1] == "" {
		newLines = newLines[:n-1]
	}
	// common prefix
	p := 0
	for p < len(oldLines) && p < len(newLines) && oldLines[p] == newLines[p] {
		p++
	}
	// common suffix (not overlapping prefix)
	s := 0
	for s < len(oldLines)-p && s < len(newLines)-p && oldLines[len(oldLines)-1-s] == newLines[len(newLines)-1-s] {
		s++
	}
	ctxStart := p - 3
	if ctxStart < 0 {
		ctxStart = 0
	}
	ctxEndOld := len(oldLines) - s + 3
	if ctxEndOld > len(oldLines) {
		ctxEndOld = len(oldLines)
	}
	ctxEndNew := len(newLines) - s + 3
	if ctxEndNew > len(newLines) {
		ctxEndNew = len(newLines)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", path, path, path, path)
	fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", ctxStart+1, ctxEndOld-ctxStart, ctxStart+1, ctxEndNew-ctxStart)
	for i := ctxStart; i < ctxEndOld && i < p; i++ {
		b.WriteByte(' ')
		b.WriteString(oldLines[i])
		b.WriteByte('\n')
	}
	for i := p; i < len(oldLines)-s; i++ {
		b.WriteByte('-')
		b.WriteString(oldLines[i])
		b.WriteByte('\n')
	}
	for i := p; i < len(newLines)-s; i++ {
		b.WriteByte('+')
		b.WriteString(newLines[i])
		b.WriteByte('\n')
	}
	for i := len(oldLines) - s; i < ctxEndOld; i++ {
		b.WriteByte(' ')
		b.WriteString(oldLines[i])
		b.WriteByte('\n')
	}
	return b.String()
}
