# Smolspec: Compact Dashboard View

## Problem

The current realtime dashboard uses 8-12 terminal lines with progress bars. For users who want to keep CCU visible in a small terminal pane or tmux split, a single-line view with just the essential numbers would be more practical.

## Solution

Add a `compact` view mode that renders the entire dashboard on a single line using colour-coded values instead of progress bars.

### Output format

```
Session: 45% | Weekly: 62% (S:58% O:71%) | $2.10/hr | Resets 3:42 PM | 🔮 ~2:15 PM
```

**Segments (left to right):**

| Segment | Data source | Colour logic | When hidden |
|---------|------------|--------------|-------------|
| `Session: 45%` | OAuth: `FiveHour.Utilisation`; JSONL: cost-based % | Green→red gradient (`GetPercentageStyle`) | Never |
| `Weekly: 62%` | OAuth: `SevenDay*.Utilisation`; JSONL: calculated hours | Green→red gradient | `ShowWeekly` is false |
| `(S:58% O:71%)` | Per-model weekly breakdown | Sonnet=blue, Opus=pink (`GetModelStyle`) | Only one model has data, or no OAuth |
| `$2.10/hr` | `calculateCostBurnRateFromSessions()` | Green→red where 100% = `CostLimitUSD / 5h` | Never |
| `Resets 3:42 PM` | OAuth: `FiveHour.ResetsAt` + 5h; JSONL: `EndTime` | White | Never |
| `🔮 ~2:15 PM` | `PredictCostDepletion()` result | Red <10min, orange <30min, green otherwise | No prediction available |

### Alerts

Alerts append to the line instead of rendering as separate bordered boxes:

- **>95% session or weekly**: Append ` 🚨 CRITICAL` in red
- **>85% session or weekly**: Append ` ⚠️ WARNING` in magenta
- **Unused utilisation expiring**: Append ` ✈️ expiring` in pink (< 1hr left, < 75% used)

Only show the highest-severity alert when multiple apply.

### Separator

Segments separated by ` | ` in muted colour (`ColorMuted`).

### No session fallback

When `CurrentSession` is nil, render: `"No active session found"` using `WarningStyle` (same as the full dashboard).

### Stale data

When session has expired, dim the entire line and append `(stale)`.

## Changes

### 1. `internal/models/config.go`
- Add `ViewModeCompact ViewMode = "compact"`

### 2. `internal/config/config.go`
- Add `"compact"` to view mode validation case
- Update help text and error message

### 3. `internal/app/app.go`
- Add `case models.ViewModeCompact:` in `View()` that builds `DashboardData` and calls `ui.RenderDashboardCompact(data)`

### 4. `internal/ui/dashboard.go`
- Add `RenderDashboardCompact(data DashboardData) string` function
- Reuses existing helpers: `calculateCostBurnRateFromSessions()`, `getSessionDistributionString()`, `GetPercentageStyle()`, `GetModelStyle()`
- No new styles needed — everything exists in `styles.go`

### 5. `internal/ui/dashboard_test.go`
- Add `TestRenderDashboardCompact` with table-driven cases:
  - OAuth data present → full line with all segments
  - JSONL fallback → line without per-model weekly breakdown
  - ShowWeekly=false → no weekly segment
  - High utilisation → alert appended
  - Expired session → dimmed with `(stale)`

## Decisions

1. **CLI-only** — compact mode is selected via `--view compact`. No runtime keyboard toggle.
2. **Separators stay muted** — no reactive styling on alerts.
3. **Allow wrapping** — no truncation. If the line exceeds terminal width, let the terminal wrap naturally.
