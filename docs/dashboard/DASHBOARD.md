# Prizm dashboard

Prizm serves its embedded dashboard from `prizm serve` at `http://127.0.0.1:8322/`.
It is deliberately framework-free: static HTML, shared CSS tokens in
`internal/dashboard/static/app.css`, and a small shared client in `app.js`.

## Pages

- Overview (`index.html`): live status, task queue, approvals, and agent roster.
- Operations (`v2.html`): detailed live system views.
- Agents, Workflow, Scheduler, and Settings: existing operational editors.
- Multi-Agent Runs (`multiagent-runs.html`) and the per-run execution graph page
  (`multiagent-run.html`): a read-only, live-updating, replayable view of one
  durable multi-agent run, plus pause/resume/cancel operator controls. See
  [Multi-Agent Execution Graph Dashboard](../architecture/MULTI_AGENT_EXECUTION_GRAPH.md).

The dashboard consumes the existing `/api/v1` API only. Run `go test
./internal/dashboard` after UI changes; build or restart `prizm serve` to refresh
the embedded assets.

## Information architecture

Primary navigation is Overview, Operations, Workflow, Agents, Scheduler, and
Settings. Overview answers health, active work, approvals, failures, and recent
activity. Editing remains in the existing Workflow, Scheduler, and Settings
surfaces; the dashboard does not invent new runtime controls.

Multi-Agent Runs (`multiagent-runs.html`, reachable from the nav) lists every
durable multi-agent run and links to a per-run execution graph page
(`multiagent-run.html`). That page is read-only observability plus three
narrow, existing-authority operator actions (pause/resume/cancel) — it does
not add a graph editor or a second source of runtime truth. See
[Multi-Agent Execution Graph Dashboard](../architecture/MULTI_AGENT_EXECUTION_GRAPH.md).

## Accessibility

The shared shell provides a skip link, semantic primary navigation, active-route
indication, visible keyboard focus, a responsive menu button with `aria-expanded`,
and a live service-health status. Overview uses labeled filters, table headers,
mobile labels, and explicit loading, empty, and error copy. Reduced-motion users
receive disabled decorative animation.

The multi-agent execution graph page (`multiagent-run.html`) follows the same
conventions at graph scale: every async region (loading, run overlays, replay
banner, operator status, budget-near-exhaustion warnings) is an
`aria-live="polite"` region rather than color/animation alone; graph nodes and
edges are individually focusable with descriptive `aria-label`s and respond to
`Enter`/`Space` like a click; and `prefers-reduced-motion: reduce` disables the
current-node pulse and active-edge marching-ants animations. See
[Multi-Agent Execution Graph Dashboard](../architecture/MULTI_AGENT_EXECUTION_GRAPH.md#accessibility)
for the full accessibility notes.

## Frontend performance

The embedded dashboard avoids a frontend framework and large dependencies. The
overview makes bounded concurrent requests to existing endpoints, renders only the
latest task/activity subset, uses one shared request helper with cancellation and a
timeout, and does not start unbounded polling. Data refresh is user initiated.

The multi-agent execution graph page (`multiagent-run.html`) instead live-updates
by design: it opens one server-sent-events connection per run, applies narrow DOM
patches per event, and falls back to a ~250ms debounced full-snapshot
reconciliation only for the handful of fields with no unambiguous per-event patch.
Server-side, the stream backfills in bounded batches and then polls the event
store on a fixed 750ms interval (there is no push path from SQLite) with a 30s
heartbeat. Replay mode makes no network requests at all — it steps through the
already-fetched event history client-side. See
[Multi-Agent Execution Graph Dashboard](../architecture/MULTI_AGENT_EXECUTION_GRAPH.md#live-event-behavior)
for details.

## Design system

`app.css` defines the dashboard’s dark-first semantic tokens: surfaces, text,
borders, accent, success, warning, danger, and info states; a consistent spacing
scale; responsive breakpoints; focus treatment; status badges; tables; cards; and
loading, empty, and error states. Status is always communicated with text and an
icon as well as color.

## History note

A 2026-08 UI/UX audit found split navigation and a Runs page dependent on legacy endpoints; the overhaul made the live API-backed overview the default and surfaced pending approvals/failed tasks first.

