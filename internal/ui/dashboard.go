package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/sammcj/ccu/internal/analysis"
	"github.com/sammcj/ccu/internal/models"
	"github.com/sammcj/ccu/internal/oauth"
)

// Column positions (1-based) for ANSI cursor positioning
// Using escape sequence \x1b[<n>G to move cursor to absolute column n
const (
	colPosLabel  = 5  // Column where label starts (after emoji)
	colPosBar    = 27 // Column where progress bar starts
	colPosValue  = 74 // Column where value starts (after 47-char bar)
	colPosSuffix = 86 // Column where suffix starts
)

// formatRow creates a consistently formatted progress bar row.
// Uses ANSI escape sequences to position cursor at fixed columns,
// ensuring alignment regardless of how the terminal renders emoji widths.
func formatRow(emoji, label, bar, value, suffix string) string {
	// \x1b[2K clears the entire line first (prevents ghost characters from previous frames)
	// \x1b[nG moves cursor to column n (1-based)
	var b strings.Builder
	b.WriteString("\x1b[2K") // Clear entire line first
	b.WriteString(emoji)
	b.WriteString(fmt.Sprintf("\x1b[%dG%s", colPosLabel, label))
	b.WriteString(fmt.Sprintf("\x1b[%dG%s", colPosBar, bar))
	b.WriteString(fmt.Sprintf("\x1b[%dG%s", colPosValue, value))
	if suffix != "" {
		b.WriteString(fmt.Sprintf("\x1b[%dG%s", colPosSuffix, suffix))
	}
	return b.String()
}

// DashboardData contains all data needed to render the dashboard
type DashboardData struct {
	Config         *models.Config
	Limits         models.Limits
	CurrentSession *models.SessionBlock
	AllSessions    []models.SessionBlock
	WeeklyUsage    models.WeeklyUsage
	OAuthData      *oauth.UsageData // Optional OAuth-fetched data
}

// RenderDashboard renders the realtime dashboard in a single-column layout
func RenderDashboard(data DashboardData) string {
	if data.CurrentSession == nil {
		return WarningStyle.Render("No active session found\n\nPress q or Ctrl-C to exit")
	}

	now := time.Now()
	var output []string

	const barWidth = 45

	// Weekly usage (if enabled)
	if data.Config.ShowWeekly {
		// Use OAuth for weekly if available, otherwise JSONL
		if data.OAuthData != nil && (data.OAuthData.SevenDaySonnet != nil || data.OAuthData.SevenDayOpus != nil) {
			output = append(output, renderWeeklyUsageFromOAuth(data.OAuthData, data.Limits, barWidth)...)
		} else {
			output = append(output, renderWeeklyUsageSingleColumn(data.WeeklyUsage, barWidth)...)
		}
	}

	// Calculate burn rates (tokens and cost)
	burnRate := analysis.CalculateBurnRate(data.AllSessions, now)
	costBurnRate := calculateCostBurnRateFromSessions(data.AllSessions, now)

	// Get session reset time for burn rate display
	var sessionResetTime time.Time
	if data.OAuthData != nil {
		sessionResetTime, _ = oauth.ParseResetTime(data.OAuthData.FiveHour.ResetsAt)
		// Adjust if session rolled over
		if !sessionResetTime.After(now) {
			sessionResetTime = sessionResetTime.Add(5 * time.Hour)
		}
	} else if data.CurrentSession != nil {
		sessionResetTime = data.CurrentSession.EndTime
	}

	// Show burn rates on one line
	output = append(output, renderBurnRates(burnRate, costBurnRate, data.Limits, barWidth, sessionResetTime))

	// Get session distribution for appending to session usage line
	sessionDistribution := getSessionDistributionString(data.CurrentSession)

	// If OAuth available, show OAuth-based session metrics
	if data.OAuthData != nil {
		output = append(output, renderSessionMetricsFromOAuth(data.OAuthData, sessionDistribution, barWidth, now)...)
	} else {
		// Fall back to JSONL-based metrics
		output = append(output, renderSessionCost(data.CurrentSession, data.Limits, barWidth))
		output = append(output, renderSessionMessages(data.CurrentSession, data.Limits, barWidth, burnRate))
		output = append(output, renderTimeBeforeReset(data.CurrentSession, now, barWidth))

		// Show stale data notice if the session has expired
		if data.CurrentSession.EndTime.Before(now) {
			dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))
			output = append(output, dimStyle.Render("  (session data is from a previous session - run Claude Code to refresh)"))
		}
	}

	output = append(output, "") // Blank line before prediction

	// Prediction (session + weekly combined on one line when OAuth available)
	if data.OAuthData != nil {
		// Show session cost depletion and weekly prediction on same line
		output = append(output, renderPredictionWithOAuth(data.OAuthData, data.CurrentSession, costBurnRate, data.Limits, now, data.Config.ShowWeekly))
	} else {
		output = append(output, renderPrediction(data.CurrentSession, data.Limits, now))
	}

	// Add warning if limits are approaching
	if data.OAuthData != nil {
		warning := renderOAuthLimitWarning(data.OAuthData, now)
		if warning != "" {
			output = append(output, warning)
		}
	} else {
		warning := renderSessionLimitWarning(data.CurrentSession, data.Limits)
		if warning != "" {
			output = append(output, warning)
		}
	}

	return strings.Join(output, "\n")
}

// renderWeeklyUsageSingleColumn renders weekly usage bars for single-column layout
func renderWeeklyUsageSingleColumn(weekly models.WeeklyUsage, barWidth int) []string {
	var lines []string

	// Sonnet usage
	if weekly.SonnetLimit > 0 {
		sonnetPercent := 0.0
		if weekly.SonnetLimit > 0 {
			sonnetPercent = (weekly.SonnetHours / weekly.SonnetLimit) * 100
			if sonnetPercent > 100 {
				sonnetPercent = 100
			}
		}
		filled := int((sonnetPercent / 100) * float64(barWidth-2))
		if filled > barWidth-2 {
			filled = barWidth - 2
		}
		bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", barWidth-2-filled) + "]"
		barStyle := lipgloss.NewStyle().Foreground(ColorWhite)
		percentStyle := GetPercentageStyle(sonnetPercent)
		sonnetLine := formatRow(
			"🗓️",
			"Weekly - Sonnet:",
			barStyle.Render(bar),
			percentStyle.Render(fmt.Sprintf("%.1f%%", sonnetPercent)),
			fmt.Sprintf("%.1f / %.1f hrs", weekly.SonnetHours, weekly.SonnetLimit),
		)
		lines = append(lines, sonnetLine)
	}

	// Opus usage
	if weekly.OpusLimit > 0 {
		opusPercent := 0.0
		if weekly.OpusLimit > 0 {
			opusPercent = (weekly.OpusHours / weekly.OpusLimit) * 100
			if opusPercent > 100 {
				opusPercent = 100
			}
		}
		filled := int((opusPercent / 100) * float64(barWidth-2))
		if filled > barWidth-2 {
			filled = barWidth - 2
		}
		bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", barWidth-2-filled) + "]"
		barStyle := lipgloss.NewStyle().Foreground(ColorWhite)
		percentStyle := GetPercentageStyle(opusPercent)
		opusLine := formatRow(
			"🗓️",
			"Weekly - Opus:",
			barStyle.Render(bar),
			percentStyle.Render(fmt.Sprintf("%.1f%%", opusPercent)),
			fmt.Sprintf("%.1f / %.1f hrs", weekly.OpusHours, weekly.OpusLimit),
		)
		lines = append(lines, opusLine)
	}

	return lines
}

// getSessionDistributionString returns just the distribution part without the label
// Uses cost-based distribution as this is more meaningful than token counts
// (e.g., Haiku is cheap so high token counts don't reflect actual usage impact)
func getSessionDistributionString(session *models.SessionBlock) string {
	if session == nil {
		return ""
	}

	// Calculate cost distribution by model
	modelCosts := make(map[string]float64)
	totalCost := 0.0

	for _, entry := range session.Entries {
		modelCosts[entry.Model] += entry.CostUSD
		totalCost += entry.CostUSD
	}

	if totalCost == 0 {
		return ""
	}

	// Create sorted list of models
	type modelData struct {
		name    string
		percent float64
	}

	var sortedModels []modelData
	for model, cost := range modelCosts {
		if cost > 0 {
			percent := (cost / totalCost) * 100
			sortedModels = append(sortedModels, modelData{
				name:    model,
				percent: percent,
			})
		}
	}

	// Sort by percentage descending (highest usage first)
	slices.SortFunc(sortedModels, func(a, b modelData) int {
		if a.percent > b.percent {
			return -1
		} else if a.percent < b.percent {
			return 1
		}
		return 0
	})

	// Build distribution string (without label) with colour-coded model names
	var parts []string
	for _, m := range sortedModels {
		modelName := formatModelNameSimple(m.name)
		modelStyle := GetModelStyle(m.name)
		colouredModel := modelStyle.Render(modelName)
		parts = append(parts, fmt.Sprintf("%s: %.1f%%", colouredModel, m.percent))
	}

	return "[" + strings.Join(parts, ", ") + "]"
}

// renderBurnRates renders token and cost burn rates on one line
func renderBurnRates(tokenBurnRate, costBurnRate float64, limits models.Limits, barWidth int, sessionResetTime time.Time) string {
	// Calculate what percentage of limit the burn rate represents
	// For a reasonable scale, let's assume max comfortable burn rate is hitting limit in 2 hours
	// So: maxBurnRate = limit / 120 minutes

	// Token burn rate percentage (green at low, red at high)
	tokenMaxRate := 0.0
	if limits.CostLimitUSD > 0 {
		// Use cost as primary metric; estimate ~3000 tokens per dollar for rough scaling
		tokenMaxRate = (limits.CostLimitUSD * 3000) / 120.0 // tokens per minute to hit limit in 2 hours
	}

	tokenPercent := 0.0
	if tokenMaxRate > 0 && tokenBurnRate > 0 {
		tokenPercent = (tokenBurnRate / tokenMaxRate) * 100
		if tokenPercent > 100 {
			tokenPercent = 100
		}
	}

	// Cost burn rate percentage
	costMaxRate := 0.0
	if limits.CostLimitUSD > 0 {
		costMaxRate = limits.CostLimitUSD / 120.0 // dollars per minute to hit limit in 2 hours
	}

	costPercent := 0.0
	if costMaxRate > 0 && costBurnRate > 0 {
		costPercent = (costBurnRate / costMaxRate) * 100
		if costPercent > 100 {
			costPercent = 100
		}
	}

	// Create normal sized bars for each metric
	// First bar aligns with other bars, second starts where second column info starts
	normalBarWidth := barWidth

	tokenFilled := int((tokenPercent / 100) * float64(normalBarWidth-2))
	if tokenFilled > normalBarWidth-2 {
		tokenFilled = normalBarWidth - 2
	}
	if tokenFilled < 0 {
		tokenFilled = 0
	}
	tokenBar := "[" + strings.Repeat("█", tokenFilled) + strings.Repeat("░", normalBarWidth-2-tokenFilled) + "]"
	tokenStyle := GetPercentageStyle(tokenPercent)

	costFilled := int((costPercent / 100) * float64(normalBarWidth-2))
	if costFilled > normalBarWidth-2 {
		costFilled = normalBarWidth - 2
	}
	if costFilled < 0 {
		costFilled = 0
	}
	costBar := "[" + strings.Repeat("█", costFilled) + strings.Repeat("░", normalBarWidth-2-costFilled) + "]"
	costStyle := GetPercentageStyle(costPercent)

	// Cost burn rate in dollars per hour for readability
	costPerHour := costBurnRate * 60.0

	// Colourise the burn rate values to match bar colours
	tokenValueStyle := GetPercentageStyle(tokenPercent)
	costValueStyle := GetPercentageStyle(costPercent)

	// Session reset time
	resetStr := ""
	if !sessionResetTime.IsZero() {
		whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
		resetStr = whiteStyle.Render(fmt.Sprintf("[Resets: %s]", sessionResetTime.Local().Format("3:04 PM")))
	}

	// Format using formatRow for consistent alignment
	tokenLine := formatRow(
		"🔥",
		"Burn Rate - Tokens:",
		tokenStyle.Render(tokenBar),
		tokenValueStyle.Render(fmt.Sprintf("%.0f/min", tokenBurnRate)),
		"",
	)
	costLine := formatRow(
		"💸",
		"Burn Rate - Cost:",
		costStyle.Render(costBar),
		costValueStyle.Render(fmt.Sprintf("$%.2f/hr", costPerHour)),
		resetStr,
	)
	return tokenLine + "\n" + costLine
}

// renderSessionCost renders the session cost bar
func renderSessionCost(session *models.SessionBlock, limits models.Limits, barWidth int) string {
	costPercent := 0.0
	if limits.CostLimitUSD > 0 {
		costPercent = (session.CostUSD / limits.CostLimitUSD) * 100
		if costPercent > 100 {
			costPercent = 100
		}
	}
	costFilled := int((costPercent / 100) * float64(barWidth-2))
	if costFilled > barWidth-2 {
		costFilled = barWidth - 2
	}
	costBar := "[" + strings.Repeat("█", costFilled) + strings.Repeat("░", barWidth-2-costFilled) + "]"
	// Use same green-to-red color for both bar and percentage
	costStyle := GetPercentageStyle(costPercent)

	return formatRow(
		"💸",
		"Session - Cost:",
		costStyle.Render(costBar),
		costStyle.Render(fmt.Sprintf("%.1f%%", costPercent)),
		"",
	)
}

// renderSessionMessages renders the session messages bar with burn rate on the same line
func renderSessionMessages(session *models.SessionBlock, limits models.Limits, barWidth int, burnRate float64) string {
	msgPercent := 0.0
	if limits.MessageLimit > 0 {
		msgPercent = (float64(session.MessageCount) / float64(limits.MessageLimit)) * 100
		if msgPercent > 100 {
			msgPercent = 100
		}
	}
	msgFilled := int((msgPercent / 100) * float64(barWidth-2))
	if msgFilled > barWidth-2 {
		msgFilled = barWidth - 2
	}
	msgBar := "[" + strings.Repeat("█", msgFilled) + strings.Repeat("░", barWidth-2-msgFilled) + "]"
	// Use same green-to-red color for both bar and percentage
	msgStyle := GetPercentageStyle(msgPercent)

	return formatRow(
		"📊",
		"Session - Messages:",
		msgStyle.Render(msgBar),
		msgStyle.Render(fmt.Sprintf("%.1f%%", msgPercent)),
		fmt.Sprintf("🔥 Rate: %.1f tokens/min", burnRate),
	)
}

// renderTimeBeforeReset renders time remaining bar with hours on the same line
func renderTimeBeforeReset(session *models.SessionBlock, now time.Time, barWidth int) string {
	remaining := session.RemainingDuration(now)
	sessionDuration := 5.0 // 5 hours

	// Calculate percentage remaining (inverted - starts at 100%, counts down to 0%)
	percent := 0.0
	if sessionDuration > 0 {
		percent = (remaining.Hours() / sessionDuration) * 100
		if percent < 0 {
			percent = 0
		}
		if percent > 100 {
			percent = 100
		}
	}

	// Build progress bar that empties from right to left as time runs out
	filled := int((percent / 100) * float64(barWidth-2))
	if filled > barWidth-2 {
		filled = barWidth - 2
	}
	if filled < 0 {
		filled = 0
	}
	// Reverse: empty blocks on left, filled blocks on right (drains from right to left)
	bar := "[" + strings.Repeat("░", barWidth-2-filled) + strings.Repeat("█", filled) + "]"
	// For time remaining, use gold → green gradient (100% = gold/calm, 0% = green/ready to reset)
	// Both bar and text use same colour: gold at start → green at reset
	percentStyle := GetTimeRemainingStyle(percent)

	return formatRow(
		"⏱️",
		"Time Before Reset:",
		percentStyle.Render(bar),
		percentStyle.Render(fmt.Sprintf("%.1f%%", percent)),
		percentStyle.Render(fmt.Sprintf("⏱️  Remaining: %.1f / %.1f hours", remaining.Hours(), sessionDuration)),
	)
}

// renderPrediction renders cost limit and reset time on a single line
func renderPrediction(session *models.SessionBlock, limits models.Limits, now time.Time) string {
	// If session has expired, show stale data notice instead of misleading predictions
	if session.EndTime.Before(now) {
		purpleStyle := lipgloss.NewStyle().Foreground(ColorPrediction)
		dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))
		return fmt.Sprintf("🔮 %s %s",
			purpleStyle.Render("Prediction:"),
			dimStyle.Render("Session ended - waiting for new activity or token refresh"),
		)
	}

	costBurnRate := analysis.CalculateCostBurnRate(*session, now)
	costRemaining := limits.CostLimitUSD - session.CostUSD
	if costRemaining < 0 {
		costRemaining = 0
	}

	var costDepletionStr string
	var costDepletion time.Time
	var costStyle lipgloss.Style

	if session.IsActive && costBurnRate > 0 && costRemaining > 0 {
		costDepletion = analysis.PredictCostDepletion(costBurnRate, costRemaining, now)
		if !costDepletion.IsZero() {
			costDepletionStr = costDepletion.Local().Format("3:04 PM")

			// Calculate time until cost depletion
			timeUntilDepletion := costDepletion.Sub(now)

			// Apply color based on time remaining
			if timeUntilDepletion <= 10*time.Minute {
				// Red if within 10 minutes
				costStyle = lipgloss.NewStyle().Foreground(ColorDanger)
			} else if timeUntilDepletion <= 20*time.Minute {
				// Orange if within 20 minutes
				costStyle = lipgloss.NewStyle().Foreground(ColorPrimary)
			} else if timeUntilDepletion <= 30*time.Minute {
				// Orange if within 30 minutes
				costStyle = lipgloss.NewStyle().Foreground(ColorPrimary)
			} else {
				// Green otherwise
				costStyle = lipgloss.NewStyle().Foreground(ColorSuccess)
			}
		} else {
			costDepletionStr = "N/A"
			costStyle = lipgloss.NewStyle().Foreground(ColorSuccess)
		}
	} else {
		costDepletionStr = "N/A"
		costStyle = lipgloss.NewStyle().Foreground(ColorSuccess)
	}

	// Reset time (white)
	resetTime := session.EndTime.Local()
	resetStr := resetTime.Format("3:04 PM")
	whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
	purpleStyle := lipgloss.NewStyle().Foreground(ColorPrediction)
	pinkStyle := lipgloss.NewStyle().Foreground(ColorOpus) // Mellow pink

	// Check if under 1 hour left and over 50% usage remaining (under 50% used)
	timeUntilReset := session.EndTime.Sub(now)
	usagePercent := 0.0
	if limits.CostLimitUSD > 0 {
		usagePercent = (session.CostUSD / limits.CostLimitUSD) * 100
	}

	reminder := ""
	if timeUntilReset > 0 && timeUntilReset < time.Hour && usagePercent < 75 {
		reminder = " " + pinkStyle.Render("✈️  Unused session utilisation expiring soon")
	}

	return fmt.Sprintf("🔮 %s [%s] [%s]%s",
		purpleStyle.Render("Prediction:"),
		costStyle.Render(fmt.Sprintf("Cost limited at: %s", costDepletionStr)),
		whiteStyle.Render(fmt.Sprintf("Resets: %s", resetStr)),
		reminder,
	)
}

// Helper functions

// formatModelNameSimple returns simplified model names for display.
// Converts full API names like "claude-opus-4-5-20251101" to "Opus 4.5"
func formatModelNameSimple(model string) string {
	name := strings.TrimPrefix(model, "claude-")

	// Remove date suffix if present (8-digit date like -20251101)
	parts := strings.Split(name, "-")
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		if len(last) == 8 && isNumeric(last) {
			parts = parts[:len(parts)-1]
			name = strings.Join(parts, "-")
		}
	}

	// Find model family and extract version
	families := []string{"opus", "sonnet", "haiku"}
	for _, family := range families {
		if strings.Contains(name, family) {
			idx := strings.Index(name, family)
			afterFamily := strings.TrimPrefix(name[idx+len(family):], "-")

			// Convert version dashes to dots (e.g., "4-5" -> "4.5")
			version := strings.ReplaceAll(afterFamily, "-", ".")

			familyName := strings.ToUpper(family[:1]) + family[1:]
			if version != "" {
				return familyName + " " + version
			}
			return familyName
		}
	}

	return model
}

// isNumeric checks if a string contains only digits
func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}

// renderSessionLimitWarning displays a prominent warning if session limits are approaching or critical
func renderSessionLimitWarning(session *models.SessionBlock, limits models.Limits) string {
	if session == nil {
		return ""
	}

	// Don't show warnings for expired sessions - the data is from a past session
	if session.EndTime.Before(time.Now()) {
		return ""
	}

	percent, limitType := analysis.GetSessionLimitStatus(session, limits)

	if percent > 95 {
		// Critical warning (>95%)
		warningText := fmt.Sprintf("🚨 CRITICAL: Session %s limit at %.1f%%!", limitType, percent)
		return CriticalStyle.Render(warningText)
	} else if percent > 85 {
		// Warning (>85%)
		warningText := fmt.Sprintf("⚠️ WARNING: Session %s limit at %.1f%%", limitType, percent)
		return WarningStyle.Render(warningText)
	}

	return ""
}

// renderWeeklyUsageFromOAuth renders weekly usage from OAuth data (matching JSONL style)
func renderWeeklyUsageFromOAuth(oauthData *oauth.UsageData, limits models.Limits, barWidth int) []string {
	var lines []string

	// Get weekly limits based on plan
	weeklyLimits := models.GetWeeklyLimits(strings.ToLower(limits.PlanName))

	// Combined "All models" weekly limit (always present in API response)
	{
		allModelsPercent := oauthData.SevenDay.Utilisation
		filled := int((allModelsPercent / 100) * float64(barWidth-2))
		if filled > barWidth-2 {
			filled = barWidth - 2
		}
		bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", barWidth-2-filled) + "]"

		// Parse reset time
		resetTime, err := oauth.ParseResetTime(oauthData.SevenDay.ResetsAt)
		resetStr := ""
		whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
		if err == nil {
			resetStr = whiteStyle.Render(fmt.Sprintf("[Resets: %s %s]",
				resetTime.Local().Format("Mon"),
				resetTime.Local().Format("3:04 PM")))
		}

		// Use green-to-red gradient for both bar and percentage
		barStyle := GetPercentageStyle(allModelsPercent)
		percentStyle := GetPercentageStyle(allModelsPercent)

		line := formatRow(
			"🗓️",
			"Weekly - All Models:",
			barStyle.Render(bar),
			percentStyle.Render(fmt.Sprintf("%.1f%%", allModelsPercent)),
			resetStr,
		)
		lines = append(lines, line)
	}

	// Sonnet
	if oauthData.SevenDaySonnet != nil {
		sonnetPercent := oauthData.SevenDaySonnet.Utilisation
		// Convert to filled bar amount
		filled := int((sonnetPercent / 100) * float64(barWidth-2))
		if filled > barWidth-2 {
			filled = barWidth - 2
		}
		bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", barWidth-2-filled) + "]"

		limitHours := weeklyLimits.SonnetHours
		usedHours := (sonnetPercent / 100) * limitHours

		// Use green-to-red gradient for both bar and percentage
		barStyle := GetPercentageStyle(sonnetPercent)
		percentStyle := GetPercentageStyle(sonnetPercent)

		// Hours value in parentheses
		hoursValue := GetPercentageStyle(sonnetPercent).Render(fmt.Sprintf("(%.1f / %.1f hrs)", usedHours, limitHours))

		line := formatRow(
			"🗓️",
			"Weekly - Sonnet:",
			barStyle.Render(bar),
			percentStyle.Render(fmt.Sprintf("%.1f%%", sonnetPercent)),
			hoursValue,
		)
		lines = append(lines, line)
	}

	// Opus - only show if API returns SevenDayOpus with a reset time (indicates enforced limit)
	// This auto-detects when Anthropic enables Opus weekly limits without requiring code changes
	if oauthData.SevenDayOpus != nil && oauthData.SevenDayOpus.ResetsAt != nil {
		opusPercent := oauthData.SevenDayOpus.Utilisation
		filled := int((opusPercent / 100) * float64(barWidth-2))
		if filled > barWidth-2 {
			filled = barWidth - 2
		}
		bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", barWidth-2-filled) + "]"

		// Use green-to-red gradient for both bar and percentage
		barStyle := GetPercentageStyle(opusPercent)
		percentStyle := GetPercentageStyle(opusPercent)

		// Show reset time instead of fake hours (we don't know Anthropic's actual limit)
		resetTime, err := oauth.ParseResetTime(*oauthData.SevenDayOpus.ResetsAt)
		resetStr := ""
		if err == nil {
			whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
			resetStr = whiteStyle.Render(fmt.Sprintf("[Resets: %s %s]",
				resetTime.Local().Format("Mon"),
				resetTime.Local().Format("3:04 PM")))
		}

		line := formatRow(
			"🗓️",
			"Weekly - Opus:",
			barStyle.Render(bar),
			percentStyle.Render(fmt.Sprintf("%.1f%%", opusPercent)),
			resetStr,
		)
		lines = append(lines, line)
	}

	return lines
}

// renderSessionMetricsFromOAuth renders session metrics from OAuth data (matching JSONL style)
func renderSessionMetricsFromOAuth(oauthData *oauth.UsageData, sessionDistribution string, barWidth int, now time.Time) []string {
	var lines []string

	resetTime, _ := oauth.ParseResetTime(oauthData.FiveHour.ResetsAt)

	// Check if the session has recently rolled over (ResetsAt is in the past)
	// When this happens, the Utilisation value may be stale (from the old session)
	sessionJustRolledOver := !resetTime.After(now)
	if sessionJustRolledOver {
		resetTime = resetTime.Add(5 * time.Hour)
	}

	percent := oauthData.FiveHour.Utilisation

	// If the session just rolled over and utilisation is suspiciously high for a new session,
	// the data is likely stale. Calculate expected max utilisation based on elapsed time.
	// A new session should have low utilisation proportional to time elapsed.
	if sessionJustRolledOver {
		// Calculate how long since the session started (time elapsed since ResetsAt - 5h)
		sessionStart := resetTime.Add(-5 * time.Hour)
		elapsed := now.Sub(sessionStart)

		// Maximum reasonable utilisation = (elapsed / 5 hours) * 100
		// e.g., 30 minutes into a 5-hour session = max 10% utilisation
		maxReasonablePercent := (elapsed.Hours() / 5.0) * 100
		if maxReasonablePercent < 1 {
			maxReasonablePercent = 1 // Floor at 1%
		}

		// If reported utilisation is much higher than possible, it's stale data
		if percent > maxReasonablePercent*2 {
			// Clear distribution since it's also from the old session
			sessionDistribution = ""
			percent = 0 // Show 0% for new session until API updates
		}
	}

	filled := int((percent / 100) * float64(barWidth-2))
	if filled > barWidth-2 {
		filled = barWidth - 2
	}
	bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", barWidth-2-filled) + "]"

	// Use same green-to-red colour for both bar and percentage
	usageStyle := GetPercentageStyle(percent)

	// Session usage with distribution on same line
	line := formatRow(
		"💸",
		"Session - Usage:",
		usageStyle.Render(bar),
		usageStyle.Render(fmt.Sprintf("%.1f%%", percent)),
		sessionDistribution,
	)
	lines = append(lines, line)

	timeUntilReset := time.Until(resetTime)
	totalSessionDuration := 5 * time.Hour
	remaining := timeUntilReset.Hours()
	if remaining < 0 {
		remaining = 0
	}

	// Calculate percentage remaining (starts at 100%, counts down to 0%)
	remainingPercent := (remaining / totalSessionDuration.Hours()) * 100
	if remainingPercent < 0 {
		remainingPercent = 0
	}
	if remainingPercent > 100 {
		remainingPercent = 100
	}

	// Build progress bar that empties from right to left as time runs out
	timeFilled := int((remainingPercent / 100) * float64(barWidth-2))
	if timeFilled > barWidth-2 {
		timeFilled = barWidth - 2
	}
	if timeFilled < 0 {
		timeFilled = 0
	}
	// Reverse: empty blocks on left, filled blocks on right (drains from right to left)
	timeBar := "[" + strings.Repeat("░", barWidth-2-timeFilled) + strings.Repeat("█", timeFilled) + "]"

	// For time remaining, use gold → green gradient (100% = gold/calm, 0% = green/ready to reset)
	timeStyle := GetTimeRemainingStyle(remainingPercent)

	timeLine := formatRow(
		"⏱️",
		"Time Before Reset:",
		timeStyle.Render(timeBar),
		timeStyle.Render(fmt.Sprintf("%.1f%%", remainingPercent)),
		timeStyle.Render(fmt.Sprintf("⏱️ Remaining: %.1f / %.1f hours", remaining, totalSessionDuration.Hours())),
	)
	lines = append(lines, timeLine)

	return lines
}

// renderPredictionWithOAuth renders prediction combining OAuth reset time with JSONL burn rate
func renderPredictionWithOAuth(oauthData *oauth.UsageData, session *models.SessionBlock, costBurnRate float64, limits models.Limits, now time.Time, showWeekly bool) string {
	resetTime, _ := oauth.ParseResetTime(oauthData.FiveHour.ResetsAt)

	// Check if the session has recently rolled over (ResetsAt is in the past)
	sessionJustRolledOver := !resetTime.After(now)
	if sessionJustRolledOver {
		resetTime = resetTime.Add(5 * time.Hour)
	}

	// Get utilisation, but check if it's stale after a session rollover
	utilisationPercent := oauthData.FiveHour.Utilisation
	if sessionJustRolledOver {
		sessionStart := resetTime.Add(-5 * time.Hour)
		elapsed := now.Sub(sessionStart)
		maxReasonablePercent := (elapsed.Hours() / 5.0) * 100
		if maxReasonablePercent < 1 {
			maxReasonablePercent = 1
		}
		if utilisationPercent > maxReasonablePercent*2 {
			utilisationPercent = 0 // Stale data, treat as new session
		}
	}

	resetTimeStr := resetTime.Local().Format("3:04 PM")
	whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
	purpleStyle := lipgloss.NewStyle().Foreground(ColorPrediction)
	pinkStyle := lipgloss.NewStyle().Foreground(ColorOpus)

	var costDepletionStr string
	var costStyle lipgloss.Style
	hasCostPrediction := false

	// Calculate cost depletion based on recent burn rate (passed in)
	if session != nil && session.IsActive {
		// Use OAuth percentage to calculate actual cost used (includes web + CLI)
		// session.CostUSD only includes CLI activity, which can be misleading
		costUsed := (utilisationPercent / 100.0) * limits.CostLimitUSD
		costRemaining := limits.CostLimitUSD - costUsed
		if costRemaining < 0 {
			costRemaining = 0
		}

		if costBurnRate > 0 && costRemaining > 0 {
			costDepletion := analysis.PredictCostDepletion(costBurnRate, costRemaining, now)
			if !costDepletion.IsZero() {
				hasCostPrediction = true
				costDepletionStr = costDepletion.Local().Format("3:04 PM")

				// Colour based on whether depletion is before or after reset
				if costDepletion.Before(resetTime) {
					// Cost depletion is BEFORE reset time - we'll hit limit before resetting (BAD)
					timeUntilDepletion := costDepletion.Sub(now)
					if timeUntilDepletion <= 10*time.Minute {
						costStyle = lipgloss.NewStyle().Foreground(ColorDanger)
					} else if timeUntilDepletion <= 30*time.Minute {
						costStyle = lipgloss.NewStyle().Foreground(ColorPrimary)
					} else {
						costStyle = lipgloss.NewStyle().Foreground(ColorWarning)
					}
				} else {
					// Cost depletion is after reset time - you're safe (green)
					timeAfterReset := costDepletion.Sub(resetTime)
					if timeAfterReset <= 30*time.Minute {
						costStyle = lipgloss.NewStyle().Foreground(ColorPrimary)
					} else {
						costStyle = lipgloss.NewStyle().Foreground(ColorSuccess)
					}
				}
			}
		}
	}

	// Build session prediction part
	var sessionPart string
	if hasCostPrediction {
		sessionPart = fmt.Sprintf("[%s]",
			costStyle.Render(fmt.Sprintf("Cost limited: %s", costDepletionStr)))
	} else {
		sessionPart = fmt.Sprintf("[%s]",
			whiteStyle.Render(fmt.Sprintf("Resets: %s", resetTimeStr)))
	}

	// Build weekly prediction part - only show if there's a problem (not OK)
	var weeklyPart string
	if showWeekly {
		weeklyPrediction := analysis.PredictWeeklyDepletion(oauthData, costBurnRate, limits.CostLimitUSD, now)
		if !weeklyPrediction.ResetTime.IsZero() {
			var weeklyStr string
			var weeklyStyle lipgloss.Style
			showWeeklyPart := false // Only show if there's an issue

			if weeklyPrediction.Utilisation >= 100 {
				weeklyStr = "Weekly limit exceeded!"
				weeklyStyle = lipgloss.NewStyle().Foreground(ColorDanger)
				showWeeklyPart = true
			} else if !weeklyPrediction.DepletionTime.IsZero() && weeklyPrediction.WillHitLimit {
				// Will hit limit before reset - show when
				timeUntil := weeklyPrediction.DepletionTime.Sub(now)
				weeklyDepletionStr := fmt.Sprintf("%s %s",
					weeklyPrediction.DepletionTime.Local().Format("Mon"),
					weeklyPrediction.DepletionTime.Local().Format("3:04 PM"))

				switch {
				case timeUntil <= 6*time.Hour:
					weeklyStyle = lipgloss.NewStyle().Foreground(ColorDanger) // Red
				case timeUntil <= 12*time.Hour:
					weeklyStyle = lipgloss.NewStyle().Foreground(ColorPrimary) // Orange
				default:
					// More than 12h but will still hit limit before reset - yellow
					weeklyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD700"))
				}

				weeklyStr = fmt.Sprintf("Weekly limited: %s", weeklyDepletionStr)
				showWeeklyPart = true
			}
			// Skip showing "Weekly: OK" or "Insufficient data" - only show problems

			if showWeeklyPart {
				weeklyPart = " | [" + weeklyStyle.Render(weeklyStr) + "]"
			}
		}
	}

	// Check for unused utilisation warning
	reminder := ""
	timeUntilReset := resetTime.Sub(now)
	if timeUntilReset > 0 && timeUntilReset < time.Hour && utilisationPercent < 75 {
		reminder = " | " + pinkStyle.Render("✈️  Unused session utilisation expiring soon")
	}

	// Build "Updated:" timestamp
	updatedStr := ""
	if !oauthData.FetchedAt.IsZero() {
		dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))
		updatedStr = " | " + dimStyle.Render(fmt.Sprintf("Updated: %s", oauthData.FetchedAt.Local().Format("3:04 PM")))
	}

	return fmt.Sprintf("🔮 %s %s%s%s%s",
		purpleStyle.Render("Prediction:"),
		sessionPart,
		weeklyPart,
		reminder,
		updatedStr,
	)
}

// renderOAuthLimitWarning renders warning if OAuth limits are approaching
func renderOAuthLimitWarning(oauthData *oauth.UsageData, now time.Time) string {
	percent := oauthData.FiveHour.Utilisation

	// Check if the session just rolled over - if so, high utilisation is likely stale
	resetTime, _ := oauth.ParseResetTime(oauthData.FiveHour.ResetsAt)
	if !resetTime.After(now) {
		// Session rolled over - check if utilisation is plausible
		sessionStart := resetTime
		elapsed := now.Sub(sessionStart)
		maxReasonablePercent := (elapsed.Hours() / 5.0) * 100
		if maxReasonablePercent < 1 {
			maxReasonablePercent = 1
		}

		// If utilisation is much higher than possible, it's stale - don't warn
		if percent > maxReasonablePercent*2 {
			return ""
		}
	}

	if percent > 95 {
		warningText := fmt.Sprintf("🚨 CRITICAL: Session usage at %.1f%%!", percent)
		return CriticalStyle.Render(warningText)
	} else if percent > 85 {
		warningText := fmt.Sprintf("⚠️  WARNING: Session usage at %.1f%%", percent)
		return WarningStyle.Render(warningText)
	}

	return ""
}

// calculateCostBurnRateFromSessions calculates cost burn rate using proportional overlap (like CalculateBurnRate but for cost)
func calculateCostBurnRateFromSessions(blocks []models.SessionBlock, currentTime time.Time) float64 {
	oneHourAgo := currentTime.Add(-1 * time.Hour)
	totalCost := 0.0

	for _, block := range blocks {
		if block.IsGap {
			continue
		}

		// Determine actual end time
		sessionEnd := currentTime
		if !block.IsActive && block.ActualEndTime != nil {
			sessionEnd = *block.ActualEndTime
		} else if !block.IsActive {
			sessionEnd = block.EndTime
		}

		// Check if session overlaps with last hour
		if sessionEnd.Before(oneHourAgo) {
			continue // Session ended before the hour window
		}

		if block.StartTime.After(currentTime) {
			continue // Session hasn't started yet
		}

		// Calculate overlap period
		sessionStartInHour := block.StartTime
		if oneHourAgo.After(sessionStartInHour) {
			sessionStartInHour = oneHourAgo
		}

		sessionEndInHour := sessionEnd
		if currentTime.Before(sessionEndInHour) {
			sessionEndInHour = currentTime
		}

		if sessionEndInHour.Before(sessionStartInHour) {
			continue // No overlap
		}

		// Calculate proportion of session in the hour window
		totalSessionDuration := sessionEnd.Sub(block.StartTime).Minutes()
		hourDuration := sessionEndInHour.Sub(sessionStartInHour).Minutes()

		if totalSessionDuration > 0 {
			proportion := hourDuration / totalSessionDuration
			costInHour := block.CostUSD * proportion
			totalCost += costInHour
		}
	}

	// Divide by 60 to get cost per minute (matching token burn rate calculation)
	return totalCost / 60.0
}

// RenderDashboardCompact renders a single-line compact dashboard view.
// Format: Session: 45% → 5PM (🔮 ~2:15PM) | Weekly: 62% S:42h left → THU 10PM | $2.10/hr
func RenderDashboardCompact(data DashboardData) string {
	if data.CurrentSession == nil {
		return WarningStyle.Render("No active session found")
	}

	now := time.Now()
	sep := lipgloss.NewStyle().Foreground(ColorMuted).Render(" | ")

	isStale := data.CurrentSession.EndTime.Before(now) && !data.CurrentSession.IsActive
	sessionPercent := compactSessionPercent(data)
	weeklyPercent := compactWeeklyPercent(data)
	costBurnRate := calculateCostBurnRateFromSessions(data.AllSessions, now)
	sessionResetTime := compactResetTime(data, now)

	whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
	segments := make([]string, 0, 4)

	// Session segment: "Session: 45% → 5PM (🔮 ~2:15PM)"
	sessionStr := fmt.Sprintf("Session: %s %s",
		GetPercentageStyle(sessionPercent).Render(fmt.Sprintf("%.0f%%", sessionPercent)),
		whiteStyle.Render("→ "+formatCompactTime(sessionResetTime)),
	)
	if pred := compactSessionPrediction(data, now, sessionPercent, costBurnRate); pred != "" {
		sessionStr += " " + pred
	}
	segments = append(segments, sessionStr)

	// Weekly segment: "Weekly: 42h left → THU 10PM" or "Weekly: 42h left (🔮 WED 4PM)"
	if data.Config.ShowWeekly {
		if ws := compactWeeklySegment(data, now, whiteStyle); ws != "" {
			segments = append(segments, ws)
		}
	}

	// Burn rate: "$2.10/hr"
	costPerHour := costBurnRate * 60.0
	burnPercent := 0.0
	if data.Limits.CostLimitUSD > 0 {
		maxCostPerHour := data.Limits.CostLimitUSD / 5.0
		if maxCostPerHour > 0 {
			burnPercent = min((costPerHour/maxCostPerHour)*100, 100)
		}
	}
	segments = append(segments,
		GetPercentageStyle(burnPercent).Render(fmt.Sprintf("$%.2f/hr", costPerHour)),
	)

	line := strings.Join(segments, sep)

	if alert := compactAlertSegment(sessionPercent, weeklyPercent, now, sessionResetTime); alert != "" {
		line += sep + alert
	}

	if isStale {
		dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))
		line = dimStyle.Render(line) + " " + dimStyle.Render("(stale)")
	}

	return line
}

// compactSessionPercent returns the session usage percentage, clamped to [0, 100].
func compactSessionPercent(data DashboardData) float64 {
	if data.OAuthData != nil {
		if data.OAuthData.FiveHour.Utilisation < 0 {
			return 0
		}
		if data.OAuthData.FiveHour.Utilisation > 100 {
			return 100
		}
		return data.OAuthData.FiveHour.Utilisation
	}

	if data.Limits.CostLimitUSD <= 0 {
		return 0
	}

	percent := (data.CurrentSession.CostUSD / data.Limits.CostLimitUSD) * 100
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// compactWeeklyPercent returns the weekly usage percentage, clamped to [0, 100].
// Computed unconditionally so alerts can use the value regardless of ShowWeekly.
func compactWeeklyPercent(data DashboardData) float64 {
	if data.OAuthData != nil {
		p := data.OAuthData.SevenDay.Utilisation
		if p < 0 {
			return 0
		}
		if p > 100 {
			return 100
		}
		return p
	}

	// JSONL fallback: average of sonnet and opus hours-based percentages
	count := 0
	total := 0.0
	if data.WeeklyUsage.SonnetLimit > 0 {
		total += (data.WeeklyUsage.SonnetHours / data.WeeklyUsage.SonnetLimit) * 100
		count++
	}
	if data.WeeklyUsage.OpusLimit > 0 {
		total += (data.WeeklyUsage.OpusHours / data.WeeklyUsage.OpusLimit) * 100
		count++
	}
	if count > 0 {
		p := total / float64(count)
		if p < 0 {
			return 0
		}
		return p
	}
	return 0
}

// compactResetTime returns the session reset time, conditionally adjusting
// past OAuth reset times forward by 5 hours to account for session rollover.
func compactResetTime(data DashboardData, now time.Time) time.Time {
	if data.OAuthData != nil {
		resetTime, _ := oauth.ParseResetTime(data.OAuthData.FiveHour.ResetsAt)
		if !resetTime.After(now) {
			resetTime = resetTime.Add(5 * time.Hour)
		}
		return resetTime
	}
	return data.CurrentSession.EndTime
}

// compactSessionPrediction returns a parenthetical session cost prediction like "(🔮 ~2:15PM)"
// or empty string if not applicable.
func compactSessionPrediction(data DashboardData, now time.Time, sessionPercent, costBurnRate float64) string {
	if costBurnRate <= 0 || !data.CurrentSession.IsActive {
		return ""
	}

	var costRemaining float64
	if data.OAuthData != nil {
		costUsed := (sessionPercent / 100.0) * data.Limits.CostLimitUSD
		costRemaining = data.Limits.CostLimitUSD - costUsed
	} else {
		costRemaining = data.Limits.CostLimitUSD - data.CurrentSession.CostUSD
	}

	if costRemaining <= 0 {
		return ""
	}

	costDepletion := analysis.PredictCostDepletion(costBurnRate, costRemaining, now)
	if costDepletion.IsZero() {
		return ""
	}

	timeUntil := costDepletion.Sub(now)
	var predStyle lipgloss.Style
	switch {
	case timeUntil <= 10*time.Minute:
		predStyle = lipgloss.NewStyle().Foreground(ColorDanger)
	case timeUntil <= 30*time.Minute:
		predStyle = lipgloss.NewStyle().Foreground(ColorPrimary)
	default:
		predStyle = lipgloss.NewStyle().Foreground(ColorSuccess)
	}
	return predStyle.Render(fmt.Sprintf("(🔮 ~%s)", formatCompactTime(costDepletion)))
}

// compactWeeklySegment builds the weekly segment.
// Shows "Weekly: 62% S:42h left → THU 10PM" or "Weekly: 62% S:42h left (🔮 WED 4PM)".
func compactWeeklySegment(data DashboardData, now time.Time, whiteStyle lipgloss.Style) string {
	weeklyPercent := compactWeeklyPercent(data)

	// Start with overall weekly percentage
	weeklyStr := fmt.Sprintf("Weekly: %s",
		GetPercentageStyle(weeklyPercent).Render(fmt.Sprintf("%.0f%%", weeklyPercent)),
	)

	// Add Sonnet hours remaining if available
	if sonnetHours := compactSonnetHoursRemaining(data); sonnetHours >= 0 {
		sonnetStyle := GetModelStyle("sonnet")
		weeklyStr += " " + sonnetStyle.Render(fmt.Sprintf("S:%s left", formatHoursRemaining(sonnetHours)))
	}

	// Weekly prediction or reset time (OAuth only)
	if data.OAuthData != nil {
		prediction := analysis.PredictWeeklyDepletion(data.OAuthData, 0, 0, now)

		if prediction.WillHitLimit && !prediction.DepletionTime.IsZero() {
			timeUntil := prediction.DepletionTime.Sub(now)
			var predStyle lipgloss.Style
			switch {
			case timeUntil <= 12*time.Hour:
				predStyle = lipgloss.NewStyle().Foreground(ColorDanger)
			default:
				predStyle = lipgloss.NewStyle().Foreground(ColorPrimary)
			}
			weeklyStr += " " + predStyle.Render(fmt.Sprintf("(🔮 %s)", formatCompactDayTime(prediction.DepletionTime)))
			return weeklyStr
		}

		// Weekly is fine — show reset time
		if !prediction.ResetTime.IsZero() {
			weeklyStr += " " + whiteStyle.Render("→ "+formatCompactDayTime(prediction.ResetTime))
			return weeklyStr
		}
	}

	return weeklyStr
}

// compactSonnetHoursRemaining returns estimated Sonnet hours remaining in the weekly limit.
// Returns -1 if Sonnet hours data is not available.
func compactSonnetHoursRemaining(data DashboardData) float64 {
	limits := models.GetWeeklyLimits(strings.ToLower(data.Limits.PlanName))
	if limits.SonnetHours <= 0 {
		return -1
	}

	if data.OAuthData != nil && data.OAuthData.SevenDaySonnet != nil {
		used := limits.SonnetHours * (data.OAuthData.SevenDaySonnet.Utilisation / 100)
		return max(limits.SonnetHours-used, 0)
	}

	// JSONL fallback
	if data.WeeklyUsage.SonnetLimit > 0 {
		return max(data.WeeklyUsage.SonnetLimit-data.WeeklyUsage.SonnetHours, 0)
	}

	return -1
}

// formatHoursRemaining formats hours as "42h", "4.5h", "45m", or "<1m".
func formatHoursRemaining(hours float64) string {
	if hours < 1.0/60.0 {
		return "<1m"
	}
	if hours < 1 {
		return fmt.Sprintf("%dm", int(hours*60))
	}
	if hours >= 10 {
		return fmt.Sprintf("%.0fh", hours)
	}
	s := fmt.Sprintf("%.1f", hours)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s + "h"
}

// formatCompactTime formats a time as "5PM" or "2:15PM".
func formatCompactTime(t time.Time) string {
	local := t.Local()
	if local.Minute() == 0 {
		return local.Format("3PM")
	}
	return local.Format("3:04PM")
}

// formatCompactDayTime formats a time as "WED 4PM" or "WED 4:30PM".
func formatCompactDayTime(t time.Time) string {
	local := t.Local()
	day := strings.ToUpper(local.Format("Mon"))
	if local.Minute() == 0 {
		return fmt.Sprintf("%s %s", day, local.Format("3PM"))
	}
	return fmt.Sprintf("%s %s", day, local.Format("3:04PM"))
}

// compactAlertSegment returns the highest-severity alert string, or empty string.
func compactAlertSegment(sessionPercent, weeklyPercent float64, now time.Time, resetTime time.Time) string {
	maxPercent := sessionPercent
	if weeklyPercent > maxPercent {
		maxPercent = weeklyPercent
	}

	if maxPercent > 95 {
		return lipgloss.NewStyle().Foreground(ColorDanger).Bold(true).Render("🚨 CRITICAL")
	}
	if maxPercent > 85 {
		return lipgloss.NewStyle().Foreground(ColorWarning).Render("⚠️ WARNING")
	}

	if !resetTime.IsZero() {
		timeLeft := resetTime.Sub(now)
		if timeLeft > 0 && timeLeft < time.Hour && sessionPercent < 75 {
			return lipgloss.NewStyle().Foreground(ColorOpus).Render("✈️ expiring")
		}
	}

	return ""
}
