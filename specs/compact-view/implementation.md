# Implementation Explanation: Compact Dashboard View

## Beginner Level

### What Changed
CCU (Claude Code Usage Monitor) now has a new way to display your usage information. Previously, the dashboard took up 8-12 lines in your terminal with progress bars and detailed sections. The new "compact" mode squishes everything into a single line, like a status bar.

Instead of running `ccu` and seeing a full dashboard, you can run `ccu -view=compact` and see something like:

```
Session: 45% → 5PM (🔮 ~2:15PM) | Weekly: 62% S:88h left → THU 10PM | $2.10/hr
```

Related information is grouped together — session data in one segment, weekly data in another — rather than scattered across separate pipe-delimited fields.

### Why It Matters
Users who monitor their Claude usage while working want a glanceable summary. A full dashboard is too large for a small side panel. The compact view gives you the same essential information in a single line.

### Key Concepts
- **Session segment**: Usage percentage, reset time (→), and cost depletion prediction (🔮) grouped together
- **Weekly segment**: All-models percentage, Sonnet hours remaining, and either weekly reset time (→) or weekly depletion prediction (🔮)
- **Burn rate ($/hr)**: How fast you're spending money right now
- **Prediction (🔮)**: When you'll likely run out of budget at your current pace. Session prediction is parenthetical; weekly prediction only appears when usage will hit the limit before rollover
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
| `internal/ui/dashboard.go` | Added `RenderDashboardCompact()` with grouped segments, weekly prediction, formatting helpers |
| `internal/ui/dashboard_test.go` | 21 test cases covering rendering, formatting helpers, weekly prediction scenarios |

### Implementation Approach
The compact view follows the same data flow as the existing realtime dashboard: `DashboardData` is assembled in `app.go` and passed to a render function in `ui/`. The new `RenderDashboardCompact` function builds an array of styled string segments and joins them with a muted pipe separator.

Key design choices:
- **Grouped segments**: Related data is co-located (session % + reset + prediction in one segment, weekly % + sonnet hours + weekly reset/prediction in another) rather than scattered
- **Reuses existing infrastructure**: `DashboardData`, `GetPercentageStyle()`, `GetModelStyle()`, `calculateCostBurnRateFromSessions()`, `PredictCostDepletion()`, `PredictWeeklyDepletion()` — no new types or styles needed
- **Dual data source support**: Each segment checks for OAuth data first, then falls back to JSONL-derived values (same pattern as the full dashboard)
- **Weekly prediction**: Shows depletion time (🔮) when usage will hit the weekly limit before rollover, otherwise shows the scheduled reset time (→)
- **Alert logic extracted**: `compactAlertSegment()` is a separate function that returns the highest-severity alert string, keeping the main render function linear

### Trade-offs
- **No keyboard toggle**: Compact mode is CLI-flag only (`--view compact`). Adding runtime switching would require Bubbletea key handling changes for minimal benefit since compact users likely always want compact.
- **No truncation**: If the terminal is too narrow, the line wraps naturally. This avoids complexity around measuring terminal width and deciding what to cut.
- **Stale dimming is best-effort**: Wrapping already-styled text in a dim foreground style may not uniformly dim inner ANSI sequences. This is acceptable since stale data also gets the `(stale)` suffix as a clear text indicator.

---

## Expert Level

### Technical Deep Dive
The render function follows a segment-accumulation pattern with 3 grouped segments:

1. **Session segment** — `Session: 45% → 5PM (🔮 ~2:15PM)` — groups session percentage (`compactSessionPercent`), session reset time (`compactResetTime` with `formatCompactTime`), and session cost depletion prediction (`compactSessionPrediction`). Prediction is parenthetical and only shown when burn rate > 0 and session is active.
2. **Weekly segment** — `Weekly: 62% S:88h left → THU 10PM` — groups all-models percentage (`compactWeeklyPercent`), Sonnet hours remaining (`compactSonnetHoursRemaining` with `formatHoursRemaining`), and either weekly reset time or weekly depletion prediction (`compactWeeklySegment` using `PredictWeeklyDepletion`). Weekly prediction only shown when `WillHitLimit` is true; otherwise shows reset time with `→`.
3. **Burn rate** — `$2.10/hr` — colour gradient maps to `CostLimitUSD / 5h` as 100%.

Helper functions for compact time formatting: `formatCompactTime` (`5PM`/`2:15PM`), `formatCompactDayTime` (`WED 4PM`/`WED 4:30PM`), `formatHoursRemaining` (`42h`/`4.5h`/`45m`/`<1m`).

Alert severity cascade: CRITICAL (>95%) > WARNING (>85%) > expiring (<1hr left, <75% used). Only the highest fires. Weekly prediction colour is never green (red <12h, orange otherwise) since predicting limit depletion is always a concern.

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
- ViewModeCompact constant and CLI plumbing
- 3 grouped segments: session (% + reset + prediction), weekly (% + sonnet hours + reset/prediction), burn rate
- Weekly depletion prediction via `PredictWeeklyDepletion()`
- Sonnet hours remaining from OAuth (`SevenDaySonnet.Utilisation`) or JSONL fallback
- Compact time formatting (`5PM`, `WED 4PM`)
- Alert system: CRITICAL, WARNING, expiring with correct severity cascade
- Stale data detection and dimming
- Nil session fallback
- 21 test cases covering rendering, formatting helpers, and weekly prediction scenarios
