# Implementation Explanation: Compact Dashboard View

## Beginner Level

### What Changed
CCU (Claude Code Usage Monitor) now has a new way to display your usage information. Previously, the dashboard took up 8-12 lines in your terminal with progress bars and detailed sections. The new "compact" mode squishes everything into a single line, like a status bar.

Instead of running `ccu` and seeing a full dashboard, you can run `ccu -view=compact` and see something like:

```
Session: 45.0% | Weekly: 62.0% (S:58% O:71%) | $2.10/hr | Resets 3:42 PM | 🔮 ~2:15 PM
```

This is useful when you want to keep CCU visible in a small terminal pane or tmux split without it taking up much space.

### Why It Matters
Users who monitor their Claude usage while working want a glanceable summary. A full dashboard is too large for a small side panel. The compact view gives you the same essential information — session usage, weekly usage, burn rate, reset time, and cost depletion prediction — in a single line.

### Key Concepts
- **Session %**: How much of your current 5-hour usage window you've consumed
- **Weekly %**: How much of your weekly usage allocation has been used
- **Burn rate ($/hr)**: How fast you're spending money right now
- **Reset time**: When your current session window resets
- **Prediction (🔮)**: When you'll likely run out of budget at your current pace
- **Alerts**: Warning indicators that appear when usage is dangerously high (>85%) or critical (>95%)

---

## Intermediate Level

### Changes Overview
The implementation touches 5 source files across 3 packages, plus spec/task documents:

| File | Change |
|------|--------|
| `internal/models/config.go` | Added `ViewModeCompact` constant |
| `internal/config/config.go` | Added `"compact"` to CLI flag validation, help text, error messages |
| `internal/app/app.go` | Added `case models.ViewModeCompact` in `View()` render switch |
| `internal/ui/dashboard.go` | Added `RenderDashboardCompact()` and `compactAlert()` functions |
| `internal/ui/dashboard_test.go` | Added 9 table-driven test cases |

### Implementation Approach
The compact view follows the same data flow as the existing realtime dashboard: `DashboardData` is assembled in `app.go` and passed to a render function in `ui/`. The new `RenderDashboardCompact` function builds an array of styled string segments and joins them with a muted pipe separator.

Key design choices:
- **Reuses existing infrastructure**: `DashboardData`, `GetPercentageStyle()`, `GetModelStyle()`, `calculateCostBurnRateFromSessions()`, `PredictCostDepletion()` — no new types or styles needed
- **Dual data source support**: Each segment checks for OAuth data first, then falls back to JSONL-derived values (same pattern as the full dashboard)
- **Alert logic extracted**: `compactAlert()` is a separate function that returns the highest-severity alert string, keeping the main render function linear

### Trade-offs
- **No keyboard toggle**: Compact mode is CLI-flag only (`--view compact`). Adding runtime switching would require Bubbletea key handling changes for minimal benefit since compact users likely always want compact.
- **No truncation**: If the terminal is too narrow, the line wraps naturally. This avoids complexity around measuring terminal width and deciding what to cut.
- **Stale dimming is best-effort**: Wrapping already-styled text in a dim foreground style may not uniformly dim inner ANSI sequences. This is acceptable since stale data also gets the `(stale)` suffix as a clear text indicator.

---

## Expert Level

### Technical Deep Dive
The render function (`dashboard.go:1037-1176`) follows a segment-accumulation pattern:

1. **Session %** — OAuth `FiveHour.Utilisation` or cost-based fallback `(CostUSD / CostLimitUSD) * 100`, capped at 100%
2. **Weekly %** — Computed early (before the ShowWeekly guard) so it's available for both the display segment and the alert function. JSONL fallback averages per-model hours-based percentages.
3. **Per-model breakdown** — Only shown when both `SevenDaySonnet` and `SevenDayOpus` are non-nil (OAuth only).
4. **Burn rate** — Uses `calculateCostBurnRateFromSessions()` (tokens/minute cost), converted to $/hr. The colour gradient maps to `CostLimitUSD / 5h` as 100%.
5. **Reset time** — OAuth: `ParseResetTime()` + 5h if in past. JSONL: session `EndTime`.
6. **Prediction** — Only rendered when `costBurnRate > 0` and session is active. Uses `PredictCostDepletion()` from the analysis package.

Alert severity cascade: CRITICAL (>95%) > WARNING (>85%) > expiring (<1hr left, <75% used). Only the highest fires.

The `compactAlert` function receives pre-computed `weeklyPercent` and `now` to avoid recomputing weekly percentage from data sources (which was a bug in the initial implementation — JSONL weekly data was ignored in alerts) and to use a consistent time reference.

### Architecture Impact
- **Zero new dependencies**: No new packages, types, or styles introduced
- **Additive only**: All changes are new code paths behind the `ViewModeCompact` constant. No existing behavior is modified.
- **The compact view shares no Bubbletea model state**: It renders a plain string from `DashboardData`, same as the full dashboard. This means it inherits the same refresh behavior and data staleness detection.

### Potential Issues
- **Stale detection heuristic differs from full dashboard**: The compact view uses `EndTime.Before(now) && !IsActive` while the full OAuth dashboard has a more sophisticated staleness check based on elapsed time vs. reasonable utilisation percentage. The compact approach is simpler but may not detect all stale states in OAuth mode (e.g., session just rolled over with lingering high utilisation).
- **Prediction accuracy**: When `costBurnRate` is derived from sessions with no recent activity, the prediction may be misleading. This is inherited from the full dashboard, not specific to compact view.
- **ANSI nesting for stale**: The dim style wrapping may produce doubled escape sequences. Terminal emulators handle this differently — most will show it correctly, but some may not dim uniformly.

## Completeness Assessment

### Fully Implemented
- ViewModeCompact constant and CLI plumbing (tasks 1-3)
- All 6 spec segments: session %, weekly %, per-model breakdown, burn rate, reset time, prediction
- Alert system: CRITICAL, WARNING, expiring with correct severity cascade
- Stale data detection and dimming
- Nil session fallback
- Muted pipe separators
- 9 table-driven test cases covering all spec scenarios plus JSONL weekly alert regression

### Partially Implemented
- None identified

### Missing
- None identified. All requirements from the smolspec are addressed.
