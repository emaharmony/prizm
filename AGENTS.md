# AGENTS.md

## Token-Saving Context Gathering Rule

Before reading large files, scanning broad folders, or loading large code blocks
into context, use the Ollama context-scout model.

**Host note (2026-11-28):** `qwen3.5:9b` is served by the Snippy Ollama host
(100.91.144.40:11434), not the local Mac mini. The mini runs moondream,
nomic-embed-text, and nemotron-3-nano:4b — it cannot serve qwen3.5:9b. If you
are ON the Mac mini, skip the scout (or call Snippy over the tailnet) and
continue with normal search.

Goal:

- Save Codex tokens.
- Avoid dumping full files into the main context unless necessary.
- Build a compressed, task-specific context pack first.

Default scout model:

- `qwen3.5:9b` (Snippy host only; verified 2026-11-28)

Process:

1. Restate the user's task in one sentence.
2. Identify likely relevant files using cheap local commands first:
   - `git ls-files`
   - `rg`
   - `fd` / `find`
   - package/project manifests
   - route/module names
3. Do not open entire large files immediately.
4. Send only filenames, symbols, small snippets, errors, and search hits to
   Ollama.
5. Ask Ollama to produce a compact context summary with:
   - relevant files
   - likely entry points
   - important functions/classes
   - architecture notes
   - risks/unknowns
   - recommended files to inspect next
6. Save the result to `.codex/context/last-context.md`.
7. Read that context pack before doing deeper analysis.
8. Only load full source files into Codex context when the context pack says
   they are directly relevant.
9. If the Ollama context scout fails, continue with normal search, but keep
   context minimal.

Never send secrets to Ollama:

- `.env` files
- private keys
- tokens
- passwords
- production credentials
- customer/user data
- SSH keys
- cloud credentials

Preferred command shape:

```bash
mkdir -p .codex/context
git ls-files | rg "REPLACE_WITH_TASK_KEYWORDS" > .codex/context/candidate-files.txt
ollama run qwen3.5:9b < .codex/context/context-scout-prompt.txt > .codex/context/last-context.md
```

## Package Boundary Rules

Before generating or changing Prizm code, read and follow
[Package Boundaries](docs/architecture/PACKAGE_BOUNDARIES.md).

- Packages MUST represent bounded domains, not helper categories.
- Code MUST be placed with the domain that owns its invariants, not with the
  most convenient caller.
- A package MUST NOT be introduced only because a file is large or code appears
  reusable.
- Utility-style packages require explicit architectural justification and a
  domain-specific name.
- Every architectural PR that introduces a new package MUST include the
  package-justification template from `PACKAGE_BOUNDARIES.md`.
- If ownership is ambiguous, resolve the boundary before generating code.

## Roadmap and Work Log Discipline

For every project implementation, debugging, review, or planning session, read
[Prizm Roadmap](docs/architecture/PRIZM_ROADMAP.md), the current
[Plan of Action](docs/operations/PLAN_OF_ACTION.md), and the latest
[Work Log](docs/operations/WORK_LOG.md) entry before deeper work. At session
end, update the plan handoff and append a work-log entry that references the
applicable roadmap IDs, evidence, risks, and next action. Do not record secrets
or user data in the work log.
