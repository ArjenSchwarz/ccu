---
references:
    - specs/compact-view/smolspec.md
---
# Compact Dashboard View

## Plumbing

- [x] 1. Add ViewModeCompact constant <!-- id:gbuct2b -->
  - Add ViewModeCompact ViewMode = compact to the ViewMode enum in internal/models/config.go
  - Stream: 1
  - References: internal/models/config.go, specs/compact-view/smolspec.md

- [x] 2. Add compact to CLI flag validation <!-- id:gbuct2c -->
  - Add compact to the view mode switch case in internal/config/config.go
  - Update the error message to include compact as valid option
  - Update help text for --view flag
  - Blocked-by: gbuct2b (Add ViewModeCompact constant)
  - Stream: 1
  - References: internal/config/config.go

- [x] 3. Add compact case to View() render switch <!-- id:gbuct2d -->
  - Add case models.ViewModeCompact in the View() method in internal/app/app.go
  - Build DashboardData and call ui.RenderDashboardCompact(data)
  - Same data assembly as the realtime default case
  - Blocked-by: gbuct2b (Add ViewModeCompact constant)
  - Stream: 1
  - References: internal/app/app.go

## Implementation

- [ ] 4. Write tests for RenderDashboardCompact <!-- id:gbuct2e -->
  - Add TestRenderDashboardCompact to internal/ui/dashboard_test.go
  - Table-driven test cases: OAuth full line, JSONL without per-model breakdown, ShowWeekly=false hides weekly, >95% CRITICAL alert, >85% WARNING alert, expired session dimmed with (stale), nil session returns warning, no prediction omits segment
  - Blocked-by: gbuct2b (Add ViewModeCompact constant)
  - Stream: 1
  - References: internal/ui/dashboard_test.go, specs/compact-view/smolspec.md

- [ ] 5. Implement RenderDashboardCompact function <!-- id:gbuct2f -->
  - Add RenderDashboardCompact(data DashboardData) string to internal/ui/dashboard.go
  - Nil session check: return WarningStyle No active session found
  - Segment: Session % from OAuth FiveHour.Utilisation or JSONL cost-based %, coloured with GetPercentageStyle
  - Segment: Weekly % from OAuth SevenDay utilisation or JSONL hours-based %, hidden when ShowWeekly=false
  - Segment: Per-model breakdown (S:x% O:y%) from OAuth data, hidden when only one model or no OAuth
  - Segment: Burn rate $/hr from calculateCostBurnRateFromSessions(), green-to-red where 100% = CostLimitUSD/5h
  - Segment: Resets time from OAuth FiveHour.ResetsAt+5h or JSONL EndTime, white
  - Segment: Prediction from PredictCostDepletion(), red <10min / orange <30min / green otherwise
  - Join segments with muted pipe separator (ColorMuted)
  - Append highest-severity alert: CRITICAL (red) >95%, WARNING (magenta) >85%, expiring (pink) <1hr and <75%
  - Stale data: dim entire line and append (stale) when session expired
  - Blocked-by: gbuct2e (Write tests for RenderDashboardCompact)
  - Stream: 1
  - References: internal/ui/dashboard.go, internal/ui/styles.go, specs/compact-view/smolspec.md

## Verification

- [ ] 6. Verify all tests pass and lint clean <!-- id:gbuct2g -->
  - Run make test to verify all tests pass with race detection
  - Run make lint to verify no linting issues
  - Fix any issues found
  - Blocked-by: gbuct2c (Add compact to CLI flag validation), gbuct2d (Add compact case to View() render switch), gbuct2f (Implement RenderDashboardCompact function)
  - Stream: 1
