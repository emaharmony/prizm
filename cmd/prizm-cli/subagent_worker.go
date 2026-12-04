package main

import (
	stdcontext "context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/emaharmony/prizm/internal/agent"
	"github.com/emaharmony/prizm/internal/event"
	"github.com/emaharmony/prizm/internal/orchestrator"
	"github.com/emaharmony/prizm/internal/provider"
	"github.com/emaharmony/prizm/internal/safety"
	"github.com/emaharmony/prizm/internal/sandbox"
	"github.com/emaharmony/prizm/internal/subagent"
	"github.com/emaharmony/prizm/internal/tool"
	v2 "github.com/emaharmony/prizm/internal/workflow/v2"
	"github.com/nats-io/nats.go"
)

// subagent_worker.go wires the generic sub-agent worker (internal/subagent) into
// serve: it subscribes to the delegation subject, runs each TaskPacket through a
// bounded tool-loop backed by the real provider registry + tool executor, and
// publishes the TaskCompletion back. This is what makes delegated sub-agents
// genuinely autonomous (V58). Feature-flagged via PRIZM_SUBAGENT_WORKER so it is
// inert — zero behavior change — until explicitly enabled.

const (
	subAgentDelegationSubject = "prizm.agent.openclaw"
	subAgentCompletionSubject = "prizm.workflow.task.complete"
	// subAgentMaxConcurrency bounds simultaneous sub-agent task runs.
	subAgentMaxConcurrency = 4
)

// subAgentResolver resolves an agent id to its runtime from the loaded config.
type subAgentResolver struct {
	agents map[string]subagent.AgentRuntime
}

func newSubAgentResolver(cfg *orchestrator.Config) *subAgentResolver {
	m := make(map[string]subagent.AgentRuntime, len(cfg.Agents))
	for _, a := range cfg.Agents {
		m[a.ID] = subagent.AgentRuntime{
			AgentID:         a.ID,
			Provider:        a.Provider,
			Model:           a.Model,
			ReasoningEffort: a.ReasoningEffort,
			Capabilities:    append([]string(nil), a.Capabilities...),
		}
	}
	return &subAgentResolver{agents: m}
}

func (r *subAgentResolver) Resolve(id string) (subagent.AgentRuntime, bool) {
	rt, ok := r.agents[id]
	return rt, ok
}

// subAgentRepoRoot picks the git repo sub-agent worktrees are cut from: the
// default project's repo, else the workspace. Empty disables isolation.
func subAgentRepoRoot(cfg *orchestrator.Config) string {
	if p := cfg.DefaultProject(); p != nil && p.RepoPath != "" {
		return p.RepoPath
	}
	return cfg.Prizm.Workspace
}

// subAgentBackend binds an agent runtime to live provider + tool execution
// callbacks, reusing the same text-generation + JSON-contract parsing the gated
// loop uses.
type subAgentBackend struct {
	providers            *provider.ProviderRegistry
	exec                 *tool.Executor // shared executor (no worktree isolation)
	toolReg              *tool.Registry // shared registry, source for non-root tools
	protectedBranch      string         // branch git_commit/git_push in worktree executors must refuse to write to
	approvalStore        tool.ApprovalStorer
	worktreeRoot         string // canonical <repo>/.prizm/worktrees root for native-tool providers
	toolEventSinkFactory subagent.ToolEventSinkFactory
	sandboxMode          bool
	sandboxApprovalMode  bool
	sandboxConfig        *sandbox.Config
}

// SetToolEventSinkFactory wires a durable per-task event sink into this worker
// adapter. The factory receives only trusted task identity and must not be
// used to forward prompts, arguments, or tool output.
func (b *subAgentBackend) SetToolEventSinkFactory(factory subagent.ToolEventSinkFactory) {
	b.toolEventSinkFactory = factory
}

// subAgentWorktreeMaxFileSize matches serve's builtin file-size cap.
const subAgentWorktreeMaxFileSize = 10 * 1024 * 1024

// executorFor returns the tool executor for a run. With no worktree it's the
// shared executor; with a worktree it builds a per-run executor whose file and
// git tools are rooted at the worktree (read/write roots = the worktree), so
// write_file/create_directory are isolated too — not just git (V58 4d). Shared,
// root-agnostic tools (research, image, skill, MCP, state, plan) are copied from
// the main registry so the sub-agent keeps its full toolset. Same policy as the
// shared executor.
func (b *subAgentBackend) executorFor(workDir string) *tool.Executor {
	if workDir == "" || b.toolReg == nil {
		return b.exec
	}
	reg := tool.NewRegistry()
	roots := []string{workDir}
	tool.RegisterBuiltinsWithRoots(reg, workDir, subAgentWorktreeMaxFileSize, roots, roots)
	_ = reg.Register(&tool.WriteFileProposal{WorkspaceRoot: workDir, AllowedPaths: roots})
	_ = reg.Register(&tool.ApplyPatchProposal{WorkspaceRoot: workDir, AllowedPaths: roots})
	_ = reg.Register(&tool.CreateDirectoryProposal{WorkspaceRoot: workDir, AllowedPaths: roots})
	_ = reg.Register(&tool.WriteFileDirect{WorkspaceRoot: workDir, AllowedPaths: roots})
	_ = reg.Register(&tool.CreateDirectoryDirect{WorkspaceRoot: workDir, AllowedPaths: roots})
	_ = reg.Register(&tool.GitAddTool{ToolPaths: tool.ToolPaths{WorkspaceRoot: workDir, AllowedPaths: roots}})
	_ = reg.Register(&tool.GitCommitTool{ToolPaths: tool.ToolPaths{WorkspaceRoot: workDir, AllowedPaths: roots}, ProtectedBranch: b.protectedBranch})
	_ = reg.Register(&tool.GitPushTool{ToolPaths: tool.ToolPaths{WorkspaceRoot: workDir, AllowedPaths: roots}, ProtectedBranch: b.protectedBranch})
	// Copy every shared tool not already provided as a worktree-rooted version
	// (research/image/skill/MCP/state/plan/read-only git). Same instance reuse
	// keeps live MCP client connections intact.
	for _, name := range b.toolReg.List() {
		if _, err := reg.Resolve(name); err == nil {
			continue // worktree-rooted version already registered
		}
		if t, err := b.toolReg.Resolve(name); err == nil {
			_ = reg.Register(t)
		}
	}
	executor := tool.NewExecutor(reg, b.exec.Policy) // b.exec.Policy is already *PolicyConfig
	if b.approvalStore != nil {
		executor.SetApprovalStore(b.approvalStore)
	}
	return executor
}

func (b *subAgentBackend) Bind(rt subagent.AgentRuntime) (subagent.LLMFunc, subagent.Parser, subagent.ToolExec, error) {
	if rt.ToolEventSink == nil && b.toolEventSinkFactory != nil {
		rt.ToolEventSink = b.toolEventSinkFactory(rt)
	}
	prov, err := b.providers.Get(rt.Model)
	if err != nil {
		return nil, nil, nil, err
	}

	// Per-run executor: rooted at the task's worktree when isolated, so all
	// file + git tools (not just git) operate inside it.
	var ex *tool.Executor
	if b.sandboxApprovalMode && hasSubAgentCapability(rt, "code") {
		var err error
		ex, err = b.sandboxApprovalExecutor(rt)
		if err != nil {
			return nil, nil, nil, err
		}
	} else if b.sandboxMode && hasSubAgentCapability(rt, "code") {
		var err error
		ex, err = b.sandboxExecutor(rt.WorkDir)
		if err != nil {
			return nil, nil, nil, err
		}
	} else {
		ex = b.executorFor(rt.WorkDir)
	}

	llm := func(ctx stdcontext.Context, msgs []v2.Message, allowance subagent.ReplyAllowance) (subagent.Turn, error) {
		replyMaxTokens := allowance.MaxTokens
		var sb strings.Builder
		for _, m := range msgs {
			sb.WriteString(m.Content)
			sb.WriteString("\n\n")
		}
		request := provider.GenerateRequest{
			Agent: rt.AgentID, Model: rt.Model, Prompt: sb.String(),
			Temperature: 0.7, MaxTokens: replyMaxTokens,
		}
		var resp provider.GenerateResponse
		var gerr error
		if scoped, ok := prov.(provider.RunScopedProvider); ok {
			workspace, scopeErr := b.validateScopedWorkspace(rt.WorkDir)
			if scopeErr != nil {
				return subagent.Turn{}, scopeErr
			}
			resp, gerr = scoped.GenerateInRunScope(ctx, request, provider.RunScope{Workspace: workspace, ReadOnly: true})
		} else if native, ok := prov.(provider.NativeToolProvider); ok && native.UsesNativeTools() {
			return subagent.Turn{}, fmt.Errorf("native-tool provider cannot guarantee an isolated read-only run scope")
		} else if chat, ok := prov.(provider.ChatProvider); ok {
			messages := make([]provider.ChatMessage, 0, len(msgs))
			for _, msg := range msgs {
				messages = append(messages, provider.ChatMessage{Role: msg.Role, Content: msg.Content})
			}
			chatResp, chatErr := chat.ChatGenerate(ctx, provider.ChatGenerateRequest{
				Agent: rt.AgentID, Model: rt.Model, Messages: messages,
				Temperature: 0.7, MaxTokens: replyMaxTokens,
				ReasoningEffort: subAgentReasoningEffort(rt.Model, rt.ReasoningEffort),
				Format:          "json",
			})
			if chatErr != nil {
				return subagent.Turn{}, chatErr
			}
			if chatResp.HasToolCalls() {
				return subagent.Turn{}, fmt.Errorf("native tool calls are not enabled in the delegated role runner")
			}
			if replyMaxTokens > 0 && strings.TrimSpace(chatResp.Content) == "" && chatResp.OutputTokens >= replyMaxTokens {
				return subagent.Turn{}, fmt.Errorf("model exhausted the %d-token reply allowance without final content", replyMaxTokens)
			}
			return subagent.Turn{Text: chatResp.Content, PromptTokens: chatResp.PromptTokens, CompletionTokens: chatResp.OutputTokens}, nil
		} else {
			resp, gerr = prov.Generate(ctx, request)
		}
		if gerr != nil {
			return subagent.Turn{}, gerr
		}
		return subagent.Turn{Text: resp.Text, PromptTokens: resp.PromptTokens, CompletionTokens: resp.OutputTokens}, nil
	}

	parse := func(text string) subagent.Action {
		return parseSubAgentAction(text)
	}

	execFn := func(ctx stdcontext.Context, toolName string, input map[string]any) (string, error) {
		// The executor's tools are already rooted at the worktree (executorFor),
		// so no per-call repo_path injection is needed.
		execInput := make(map[string]any, len(input)+1)
		for key, value := range input {
			execInput[key] = value
		}
		if toolName == "apply_patch_proposal" {
			if _, isEdit := execInput["edits"]; isEdit {
				// Native-edit lane (Batch 11, opt-in): structured edit intent.
				// Outside the explicit flag the lane stays denied (default).
				if os.Getenv("PRIZM_SUBAGENT_NATIVE_EDIT") != "1" {
					return "", &subagent.SafeFailureError{Code: "malformed_tool_input", Tool: toolName}
				}
				execInput, err = subagent.NormalizeEditIntentInput(ctx, rt.WorkDir, execInput)
			} else {
				execInput, err = subagent.NormalizeApplyPatchInput(ctx, rt.WorkDir, execInput)
			}
			if err != nil {
				return "", &subagent.CorrectableToolError{Code: "patch_validation_failed"}
			}
		}
		if toolName == "read_file" {
			if _, ok := execInput["start_line"]; !ok {
				execInput["start_line"] = 1
			}
			if _, ok := execInput["max_lines"]; !ok {
				execInput["max_lines"] = 80
			}
			if requested, ok := numericToolInput(execInput["max_bytes"]); !ok || requested <= 0 || requested > subAgentReadPageBytes {
				execInput["max_bytes"] = subAgentReadPageBytes
			}
		}
		project := "subagent"
		correlationID := rt.AgentID
		if rt.RunID != "" {
			execInput["_run_id"] = rt.RunID
			project = "multiagent"
			correlationID = rt.RunID
		}
		if rt.ExecutionKey != "" {
			execInput["_execution_key"] = rt.ExecutionKey
			correlationID = rt.ExecutionKey
		}
		res, xerr := ex.ExecuteWithPolicy(
			ctx, toolName, rt.AgentID, project, correlationID, execInput)
		if xerr != nil {
			return "", xerr
		}
		if failure := subAgentToolFailure(toolName, res); failure != nil {
			return "", failure
		}
		if toolName == "read_file" {
			encoded, marshalErr := json.Marshal(res.Output)
			if marshalErr != nil {
				return "", fmt.Errorf("encode read_file result: %w", marshalErr)
			}
			if len(encoded) > subagentToolFeedbackBytes {
				return "", fmt.Errorf("read_file page metadata exceeded bounded feedback envelope")
			}
			return string(encoded), nil
		}
		return fmt.Sprintf("%v", res.Output), nil
	}

	return llm, parse, execFn, nil
}

func subAgentToolFailure(toolName string, result tool.ToolResult) error {
	if result.Success {
		return nil
	}
	if toolName == "apply_patch_proposal" && result.FailureEffect == tool.FailureEffectNoEffects {
		return &subagent.CorrectableToolError{Code: "patch_validation_failed"}
	}
	if result.Error != "" {
		return fmt.Errorf("%s", result.Error)
	}
	return fmt.Errorf("tool %s failed", toolName)
}

const (
	subAgentReadPageBytes     = 1024
	subagentToolFeedbackBytes = 3000
)

func numericToolInput(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case float64:
		return int(n), n == float64(int(n))
	default:
		return 0, false
	}
}

func subAgentReasoningEffort(model, configured string) string {
	if effort := strings.TrimSpace(configured); effort != "" {
		return effort
	}
	if strings.EqualFold(strings.TrimSpace(model), "glm-5.3:cloud") {
		return "low"
	}
	return ""
}

func (b *subAgentBackend) validateScopedWorkspace(workDir string) (string, error) {
	if strings.TrimSpace(workDir) == "" || strings.TrimSpace(b.worktreeRoot) == "" {
		return "", fmt.Errorf("scoped provider requires an owned run worktree")
	}
	workspace, err := filepath.Abs(workDir)
	if err != nil {
		return "", fmt.Errorf("resolve scoped provider workspace: %w", err)
	}
	root, err := filepath.Abs(b.worktreeRoot)
	if err != nil {
		return "", fmt.Errorf("resolve owned worktree root: %w", err)
	}
	if !safety.IsWithinRoot(workspace, root) || filepath.Clean(workspace) == filepath.Clean(root) {
		return "", fmt.Errorf("scoped provider workspace is outside the owned run worktree root")
	}
	info, err := os.Stat(workspace)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("scoped provider workspace is unavailable")
	}
	return workspace, nil
}

func parseSubAgentAction(text string) subagent.Action {
	if toolName, input, ok := v2.ParseCanonicalToolRequestText(text); ok {
		return subagent.Action{Tool: toolName, Input: input}
	}
	// Multi-agent role prompts require the role schema itself as the final
	// JSON object. Accept that strict object directly after ruling out the
	// tool envelope used by the generic delegated loop.
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "{") && json.Valid([]byte(trimmed)) {
		var envelope map[string]json.RawMessage
		if json.Unmarshal([]byte(trimmed), &envelope) != nil {
			return subagent.Action{}
		}
		var kind string
		if raw, exists := envelope["type"]; exists {
			_ = json.Unmarshal(raw, &kind)
		}
		logSubAgentResponseShape(envelope, kind)
		if kind == "final" {
			if content, ok := v2.ParseCanonicalFinalText(trimmed); ok {
				return subagent.Action{Final: true, Content: content}
			}
			return subagent.Action{CorrectionCode: "invalid_final_schema"}
		}
		if kind == "tool_request" {
			return subagent.Action{CorrectionCode: "malformed_tool_input"}
		}
		if kind != "" {
			return subagent.Action{CorrectionCode: "invalid_response_schema"}
		}
		return subagent.Action{Final: true, Content: trimmed}
	}
	return subagent.Action{CorrectionCode: "invalid_response_schema"}
}

func logSubAgentResponseShape(envelope map[string]json.RawMessage, kind string) {
	discriminator := "missing"
	switch kind {
	case "tool_request", "final":
		discriminator = kind
	case "":
	default:
		discriminator = "other"
	}
	toolClass := "missing"
	if raw, exists := envelope["tool"]; exists {
		var toolName string
		if json.Unmarshal(raw, &toolName) != nil {
			toolClass = "non_string"
		} else if toolName == "apply_patch_proposal" {
			toolClass = "apply_patch_proposal"
		} else {
			toolClass = "other"
		}
	}
	inputKind, inputKeys, patchKind, baseKind := "missing", 0, "missing", "missing"
	if raw, exists := envelope["input"]; exists {
		var input map[string]json.RawMessage
		if json.Unmarshal(raw, &input) == nil && input != nil {
			inputKind, inputKeys = "object", len(input)
			patchKind = jsonValueKind(input["patch"])
			baseKind = jsonValueKind(input["base_sha"])
		} else {
			inputKind = jsonValueKind(raw)
		}
	}
	log.Printf("[SUBAGENT] response_shape root_kind=object discriminator=%s top_level_keys=%d has_type=%t has_tool=%t has_input=%t has_schema_version=%t tool_class=%s input_kind=%s input_keys=%d patch_kind=%s base_sha_kind=%s",
		discriminator, len(envelope), envelope["type"] != nil, envelope["tool"] != nil, envelope["input"] != nil, envelope["schema_version"] != nil, toolClass, inputKind, inputKeys, patchKind, baseKind)
}

func jsonValueKind(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "missing"
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return "invalid"
	}
	switch value.(type) {
	case string:
		return "string"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case nil:
		return "null"
	default:
		return "other"
	}
}

// subAgentPublisher publishes completions back onto the completion subject.
type subAgentPublisher struct {
	nc      *nats.Conn
	subject string
	packet  v2.TaskPacket
}

func (p *subAgentPublisher) PublishCompletion(c v2.TaskCompletion) error {
	c.DelegationID = p.packet.DelegationID
	c.DeliveryKey = p.packet.DeliveryKey
	payload, err := json.Marshal(c)
	if err != nil {
		return err
	}
	status := event.OutcomeSucceeded
	if c.Status != "completed" {
		status = event.OutcomeFailed
	}
	out := p.outcome(status, 2, payload)
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return p.nc.Publish(p.subject, data)
}

func (p *subAgentPublisher) PublishAccepted() error {
	out := p.outcome(event.OutcomeAccepted, 1, nil)
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return p.nc.Publish(p.subject, data)
}

func (p *subAgentPublisher) outcome(status event.OutcomeStatus, sequence int64, payload []byte) event.Outcome {
	return event.Outcome{EventID: event.CommandEventID(p.packet.DeliveryKey + ":" + string(status)), CommandEventID: event.CommandEventID(p.packet.DeliveryKey), RunID: p.packet.RunID, TaskID: p.packet.TaskID, DelegationID: p.packet.DelegationID, CorrelationID: p.packet.CorrelationID, CausationID: event.CommandEventID(p.packet.DeliveryKey), DeliveryKey: p.packet.DeliveryKey, Status: status, Sequence: sequence, OccurredAt: time.Now().UTC(), Payload: payload}
}

// startSubAgentWorker subscribes the generic sub-agent worker to the delegation
// subject. Feature-flagged via PRIZM_SUBAGENT_WORKER (empty = off) so it is a
// no-op until explicitly enabled — no behavior change to existing deployments.
func startSubAgentWorker(nc *nats.Conn, providers *provider.ProviderRegistry, exec *tool.Executor, toolReg *tool.Registry, cfg *orchestrator.Config, eventSinkFactory ...subagent.ToolEventSinkFactory) {
	if os.Getenv("PRIZM_SUBAGENT_WORKER") == "" {
		return
	}
	if nc == nil || exec == nil || cfg == nil {
		log.Printf("[SUBAGENT] worker not started: missing NATS, executor, or config")
		return
	}

	var toolInfos []tool.ToolInfo
	if toolReg != nil {
		toolInfos = toolReg.ListWithDescriptions()
	}

	resolver := newSubAgentResolver(cfg)
	root := subAgentRepoRoot(cfg)
	worktreeRoot := ""
	if root != "" {
		worktreeRoot = filepath.Join(root, ".prizm", "worktrees")
	}
	backend := &subAgentBackend{providers: providers, exec: exec, toolReg: toolReg, protectedBranch: cfg.ProtectedBranch(), worktreeRoot: worktreeRoot, sandboxMode: os.Getenv("PRIZM_SUBAGENT_SANDBOX") == "oci"}
	gatedBackend := maybeGateBackend(backend)
	if len(eventSinkFactory) > 0 {
		backend.SetToolEventSinkFactory(eventSinkFactory[0])
	}
	runner := subagent.NewLoopRunner(subagent.LoopRunnerConfig{
		Backend: gatedBackend,
		// Per-agent tool scoping: keep each sub-agent in its role lane (only
		// "code"-capable agents may mutate/git-write/use MCP build tools).
		Scope: subagent.DefaultToolScope(),
		SystemPrompt: func(_ v2.TaskPacket, rt subagent.AgentRuntime) string {
			// Charter + the tool JSON contract so the model emits the
			// {"type":"tool_request"|"final"} format the parser expects.
			charter := fmt.Sprintf("You are agent %q running a single delegated task autonomously. Complete the task with your tools, then return a final answer.", rt.AgentID)
			workspace := cfg.Prizm.Workspace
			if workspace == "" {
				workspace = "."
			}
			availableTools := toolInfos
			if backend.sandboxMode && hasSubAgentCapability(rt, "code") {
				charter += " Code changes run only in the isolated, network-disabled sandbox. The returned archive is for review; you cannot apply it to the host repository."
				availableTools = sandboxToolInfos()
			}
			return charter + agent.BuildToolPromptSuffix(availableTools, workspace, workspace)
		},
	})
	worker := subagent.NewWorker(resolver, runner, 0)
	// Per-task worktree isolation for code-capable agents, rooted at the default
	// project repo (falls back to the workspace). Non-mutating agents skip it.
	if root != "" {
		worker.SetWorktrees(subagent.GitWorktreeProvider{Root: root})
	}
	// Bound concurrent sub-agent runs so a burst of delegations can't exhaust
	// resources. Parallel runs stay isolated at the git layer via V56 worktrees
	// when a task mutates files.
	sem := make(chan struct{}, subAgentMaxConcurrency)

	_, err := nc.Subscribe(subAgentDelegationSubject, func(msg *nats.Msg) {
		var packet v2.TaskPacket
		if err := json.Unmarshal(msg.Data, &packet); err != nil {
			return
		}
		// The subject also carries inter-agent chat; only act on task packets.
		if packet.Type != "task_delegation" || packet.TargetAgent == "" || packet.TaskID == "" {
			return
		}
		go func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			pub := &subAgentPublisher{nc: nc, subject: subAgentCompletionSubject, packet: packet}
			if err := pub.PublishAccepted(); err != nil {
				log.Printf("[SUBAGENT] task %s acceptance publish error: %v", packet.TaskID, err)
				return
			}
			completion, herr := worker.HandleAndPublish(stdcontext.Background(), packet, pub)
			if herr != nil {
				log.Printf("[SUBAGENT] task %s publish error: %v", packet.TaskID, herr)
			} else {
				log.Printf("[SUBAGENT] task %s → %s (agent %s)", packet.TaskID, completion.Status, packet.TargetAgent)
			}
		}()
	})
	if err != nil {
		log.Printf("[SUBAGENT] subscribe to %s failed: %v", subAgentDelegationSubject, err)
		return
	}
	log.Printf("[SUBAGENT] worker started: %s → %s", subAgentDelegationSubject, subAgentCompletionSubject)
}
