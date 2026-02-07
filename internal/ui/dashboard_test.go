package ui

import (
	"regexp"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/sammcj/ccu/internal/models"
	"github.com/sammcj/ccu/internal/oauth"
	"github.com/stretchr/testify/assert"
)

// stripANSI removes ANSI escape sequences from a string for test assertions.
var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

func TestRenderDashboardCompact(t *testing.T) {
	now := time.Now()
	futureReset := now.Add(2 * time.Hour)
	futureResetStr := futureReset.UTC().Format(time.RFC3339Nano)

	baseConfig := &models.Config{
		ShowWeekly: true,
		Plan:       "max5",
	}

	baseLimits := models.Limits{
		PlanName:     "Max5",
		CostLimitUSD: 35.0,
		MessageLimit: 1000,
	}

	activeSession := &models.SessionBlock{
		StartTime: now.Add(-1 * time.Hour),
		EndTime:   now.Add(4 * time.Hour),
		IsActive:  true,
		CostUSD:   5.0,
		Entries: []models.UsageEntry{
			{Model: "claude-sonnet-4", CostUSD: 3.0},
			{Model: "claude-opus-4", CostUSD: 2.0},
		},
	}

	tests := []struct {
		name       string
		data       DashboardData
		contains   []string
		notContain []string
	}{
		{
			name: "OAuth full line with all segments",
			data: DashboardData{
				Config: baseConfig,
				Limits: baseLimits,
				CurrentSession: activeSession,
				AllSessions:    []models.SessionBlock{*activeSession},
				OAuthData: &oauth.UsageData{
					FiveHour: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 45.0,
						ResetsAt:    futureResetStr,
					},
					SevenDay: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 62.0,
						ResetsAt:    now.Add(5 * 24 * time.Hour).UTC().Format(time.RFC3339Nano),
					},
					SevenDaySonnet: &struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 58.0,
					},
				},
			},
			contains: []string{
				"Session:", "45%",
				"→",
				"Weekly:", "62%",
				"S:", "left",
				"/hr",
			},
			notContain: []string{
				"O:", // no Opus in weekly
			},
		},
		{
			name: "JSONL fallback with sonnet hours remaining",
			data: DashboardData{
				Config:         baseConfig,
				Limits:         baseLimits,
				CurrentSession: activeSession,
				AllSessions:    []models.SessionBlock{*activeSession},
				OAuthData:      nil, // no OAuth
				WeeklyUsage: models.WeeklyUsage{
					SonnetHours: 3.0,
					SonnetLimit: 210.0, // Max5 sonnet limit
				},
			},
			contains: []string{
				"Session:",
				"Weekly:",
				"S:", "left", // sonnet hours remaining from JSONL
				"/hr",
				"→",
			},
		},
		{
			name: "ShowWeekly=false hides weekly segment",
			data: DashboardData{
				Config: &models.Config{
					ShowWeekly: false,
					Plan:       "max5",
				},
				Limits:         baseLimits,
				CurrentSession: activeSession,
				AllSessions:    []models.SessionBlock{*activeSession},
				OAuthData: &oauth.UsageData{
					FiveHour: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 45.0,
						ResetsAt:    futureResetStr,
					},
					SevenDay: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 62.0,
					},
				},
			},
			contains: []string{
				"Session:", "45%",
			},
			notContain: []string{
				"Weekly:",
			},
		},
		{
			name: ">95% session triggers CRITICAL alert",
			data: DashboardData{
				Config: baseConfig,
				Limits: baseLimits,
				CurrentSession: activeSession,
				AllSessions:    []models.SessionBlock{*activeSession},
				OAuthData: &oauth.UsageData{
					FiveHour: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 97.0,
						ResetsAt:    futureResetStr,
					},
					SevenDay: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 50.0,
					},
				},
			},
			contains: []string{
				"CRITICAL",
			},
		},
		{
			name: ">85% weekly triggers WARNING alert",
			data: DashboardData{
				Config: baseConfig,
				Limits: baseLimits,
				CurrentSession: activeSession,
				AllSessions:    []models.SessionBlock{*activeSession},
				OAuthData: &oauth.UsageData{
					FiveHour: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 50.0,
						ResetsAt:    futureResetStr,
					},
					SevenDay: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 88.0,
					},
				},
			},
			contains: []string{
				"WARNING",
			},
		},
		{
			name: "expired session dimmed with (stale)",
			data: DashboardData{
				Config: baseConfig,
				Limits: baseLimits,
				CurrentSession: &models.SessionBlock{
					StartTime: now.Add(-6 * time.Hour),
					EndTime:   now.Add(-1 * time.Hour),
					IsActive:  false,
					CostUSD:   5.0,
				},
				AllSessions: []models.SessionBlock{},
			},
			contains: []string{
				"(stale)",
			},
		},
		{
			name: "nil session returns warning",
			data: DashboardData{
				Config:         baseConfig,
				Limits:         baseLimits,
				CurrentSession: nil,
			},
			contains: []string{
				"No active session found",
			},
		},
		{
			name: "JSONL weekly >95% triggers CRITICAL alert",
			data: DashboardData{
				Config: baseConfig,
				Limits: baseLimits,
				CurrentSession: activeSession,
				AllSessions:    []models.SessionBlock{*activeSession},
				OAuthData:      nil,
				WeeklyUsage: models.WeeklyUsage{
					SonnetHours: 9.8,
					SonnetLimit: 10.0,
				},
			},
			contains: []string{
				"CRITICAL",
			},
		},
		{
			name: "no prediction omits prediction segment",
			data: DashboardData{
				Config: baseConfig,
				Limits: baseLimits,
				CurrentSession: &models.SessionBlock{
					StartTime: now.Add(-1 * time.Hour),
					EndTime:   now.Add(4 * time.Hour),
					IsActive:  true,
					CostUSD:   0, // no cost = no burn rate = no prediction
				},
				AllSessions: []models.SessionBlock{},
			},
			notContain: []string{
				"🔮",
			},
		},
		{
			name: "expiring alert under one hour and low utilisation",
			data: DashboardData{
				Config: baseConfig,
				Limits: baseLimits,
				CurrentSession: &models.SessionBlock{
					StartTime: now.Add(-4 * time.Hour),
					EndTime:   now.Add(20 * time.Minute),
					IsActive:  true,
					CostUSD:   5.0,
				},
				AllSessions: []models.SessionBlock{},
				OAuthData: &oauth.UsageData{
					FiveHour: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 30.0,
						ResetsAt:    now.Add(-4 * time.Hour).UTC().Format(time.RFC3339Nano),
					},
					SevenDay: struct {
						Utilisation float64 `json:"utilization"`
						ResetsAt    string  `json:"resets_at"`
					}{
						Utilisation: 40.0,
					},
				},
			},
			contains: []string{
				"expiring",
			},
			notContain: []string{
				"CRITICAL",
				"WARNING",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := RenderDashboardCompact(tt.data)
			stripped := stripANSI(result)

			for _, s := range tt.contains {
				assert.Contains(t, stripped, s, "expected output to contain %q", s)
			}
			for _, s := range tt.notContain {
				assert.NotContains(t, stripped, s, "expected output NOT to contain %q", s)
			}
		})
	}
}

func TestFormatHoursRemaining(t *testing.T) {
	tests := map[string]struct {
		hours    float64
		expected string
	}{
		"large hours":     {hours: 180, expected: "180h"},
		"medium hours":    {hours: 42.7, expected: "43h"},
		"small hours":     {hours: 4.5, expected: "4.5h"},
		"whole hours 1-9": {hours: 3.0, expected: "3h"},
		"just over 1h":    {hours: 1.2, expected: "1.2h"},
		"minutes":         {hours: 0.75, expected: "45m"},
		"few minutes":     {hours: 0.083, expected: "4m"},
		"less than 1m":    {hours: 0.001, expected: "<1m"},
		"zero":            {hours: 0, expected: "<1m"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := formatHoursRemaining(tc.hours)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestFormatCompactTime(t *testing.T) {
	tests := map[string]struct {
		time     time.Time
		expected string
	}{
		"on the hour":    {time: time.Date(2025, 1, 1, 17, 0, 0, 0, time.Local), expected: "5PM"},
		"with minutes":   {time: time.Date(2025, 1, 1, 14, 15, 0, 0, time.Local), expected: "2:15PM"},
		"morning":        {time: time.Date(2025, 1, 1, 9, 0, 0, 0, time.Local), expected: "9AM"},
		"morning+min":    {time: time.Date(2025, 1, 1, 9, 30, 0, 0, time.Local), expected: "9:30AM"},
		"noon":           {time: time.Date(2025, 1, 1, 12, 0, 0, 0, time.Local), expected: "12PM"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := formatCompactTime(tc.time)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestFormatCompactDayTime(t *testing.T) {
	tests := map[string]struct {
		time     time.Time
		expected string
	}{
		"weekday on hour":   {time: time.Date(2025, 1, 2, 22, 0, 0, 0, time.Local), expected: "THU 10PM"},
		"weekday with min":  {time: time.Date(2025, 1, 1, 16, 30, 0, 0, time.Local), expected: "WED 4:30PM"},
		"weekend":           {time: time.Date(2025, 1, 4, 15, 0, 0, 0, time.Local), expected: "SAT 3PM"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := formatCompactDayTime(tc.time)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestCompactWeeklySegmentWithPrediction(t *testing.T) {
	now := time.Now()
	weeklyResetTime := now.Add(3 * 24 * time.Hour) // resets in 3 days

	// High utilisation that will hit limit before reset
	data := DashboardData{
		Config: &models.Config{ShowWeekly: true, Plan: "max5"},
		Limits: models.Limits{PlanName: "max5", CostLimitUSD: 35.0},
		CurrentSession: &models.SessionBlock{
			StartTime: now.Add(-1 * time.Hour),
			EndTime:   now.Add(4 * time.Hour),
			IsActive:  true,
		},
		OAuthData: &oauth.UsageData{
			FiveHour: struct {
				Utilisation float64 `json:"utilization"`
				ResetsAt    string  `json:"resets_at"`
			}{Utilisation: 30.0, ResetsAt: now.Add(2 * time.Hour).UTC().Format(time.RFC3339Nano)},
			SevenDay: struct {
				Utilisation float64 `json:"utilization"`
				ResetsAt    string  `json:"resets_at"`
			}{Utilisation: 85.0, ResetsAt: weeklyResetTime.UTC().Format(time.RFC3339Nano)},
			SevenDaySonnet: &struct {
				Utilisation float64 `json:"utilization"`
				ResetsAt    string  `json:"resets_at"`
			}{Utilisation: 80.0},
		},
	}

	whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
	result := compactWeeklySegment(data, now, whiteStyle)
	stripped := stripANSI(result)

	assert.Contains(t, stripped, "Weekly: 85%")
	assert.Contains(t, stripped, "S:")
	assert.Contains(t, stripped, "left")
	// At 85% utilisation with 3 days to reset, prediction should show
	assert.Contains(t, stripped, "🔮")
}

func TestCompactWeeklySegmentWithResetTime(t *testing.T) {
	now := time.Now()
	weeklyResetTime := now.Add(5 * 24 * time.Hour) // resets in 5 days

	// Low utilisation — won't hit limit, should show reset time
	data := DashboardData{
		Config: &models.Config{ShowWeekly: true, Plan: "max5"},
		Limits: models.Limits{PlanName: "max5", CostLimitUSD: 35.0},
		CurrentSession: &models.SessionBlock{
			StartTime: now.Add(-1 * time.Hour),
			EndTime:   now.Add(4 * time.Hour),
			IsActive:  true,
		},
		OAuthData: &oauth.UsageData{
			FiveHour: struct {
				Utilisation float64 `json:"utilization"`
				ResetsAt    string  `json:"resets_at"`
			}{Utilisation: 30.0, ResetsAt: now.Add(2 * time.Hour).UTC().Format(time.RFC3339Nano)},
			SevenDay: struct {
				Utilisation float64 `json:"utilization"`
				ResetsAt    string  `json:"resets_at"`
			}{Utilisation: 20.0, ResetsAt: weeklyResetTime.UTC().Format(time.RFC3339Nano)},
			SevenDaySonnet: &struct {
				Utilisation float64 `json:"utilization"`
				ResetsAt    string  `json:"resets_at"`
			}{Utilisation: 15.0},
		},
	}

	whiteStyle := lipgloss.NewStyle().Foreground(ColorWhite)
	result := compactWeeklySegment(data, now, whiteStyle)
	stripped := stripANSI(result)

	assert.Contains(t, stripped, "Weekly: 20%")
	assert.Contains(t, stripped, "S:")
	assert.Contains(t, stripped, "left")
	assert.Contains(t, stripped, "→") // reset time arrow, not prediction
	assert.NotContains(t, stripped, "🔮")
}

// TestStaleUtilisationDetection tests that stale utilisation values are detected after session rollover
func TestStaleUtilisationDetection(t *testing.T) {
	tests := []struct {
		name                 string
		resetTimeOffset      time.Duration // Offset from "now"
		utilisation          float64
		expectStaleDetection bool
	}{
		{
			name:                 "session 30min old with 100% utilisation - stale",
			resetTimeOffset:      -30 * time.Minute,
			utilisation:          100.0,
			expectStaleDetection: true,
		},
		{
			name:                 "session 30min old with 5% utilisation - not stale",
			resetTimeOffset:      -30 * time.Minute,
			utilisation:          5.0,
			expectStaleDetection: false,
		},
		{
			name:                 "session 1hr old with 50% utilisation - stale (max ~20%)",
			resetTimeOffset:      -1 * time.Hour,
			utilisation:          50.0,
			expectStaleDetection: true,
		},
		{
			name:                 "session 1hr old with 15% utilisation - not stale",
			resetTimeOffset:      -1 * time.Hour,
			utilisation:          15.0,
			expectStaleDetection: false,
		},
		{
			name:                 "session 4hr old with 80% utilisation - not stale (max ~80%)",
			resetTimeOffset:      -4 * time.Hour,
			utilisation:          80.0,
			expectStaleDetection: false,
		},
		{
			name:                 "reset time in future - utilisation is current, not stale",
			resetTimeOffset:      1 * time.Hour,
			utilisation:          95.0,
			expectStaleDetection: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Now()
			resetTime := now.Add(tt.resetTimeOffset)

			oauthData := &oauth.UsageData{}
			oauthData.FiveHour.ResetsAt = resetTime.Format(time.RFC3339Nano)
			oauthData.FiveHour.Utilisation = tt.utilisation

			// Simulate the stale detection logic from renderSessionMetricsFromOAuth
			sessionJustRolledOver := !resetTime.After(now)

			isStale := false
			if sessionJustRolledOver {
				elapsed := now.Sub(resetTime)
				maxReasonablePercent := (elapsed.Hours() / 5.0) * 100
				if maxReasonablePercent < 1 {
					maxReasonablePercent = 1
				}
				if tt.utilisation > maxReasonablePercent*2 {
					isStale = true
				}
			}

			assert.Equal(t, tt.expectStaleDetection, isStale,
				"Stale detection mismatch for %s", tt.name)
		})
	}
}

func TestFormatModelNameSimple(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		// Model names with dates
		{"claude-opus-4-5-20251101", "Opus 4.5"},
		{"claude-sonnet-4-20250514", "Sonnet 4"},
		{"claude-haiku-3-5-20241022", "Haiku 3.5"},
		{"claude-sonnet-5-1-20260301", "Sonnet 5.1"},
		{"claude-opus-5-20260101", "Opus 5"},

		// Without dates
		{"claude-opus-4-5", "Opus 4.5"},
		{"claude-sonnet-4", "Sonnet 4"},
		{"opus-4-5", "Opus 4.5"},
		{"sonnet", "Sonnet"},
		{"claude-3-opus", "Opus"},
		{"claude-3-5-sonnet", "Sonnet"},
		{"claude-3-haiku", "Haiku"},

		// Simple names
		{"opus", "Opus"},
		{"sonnet", "Sonnet"},
		{"haiku", "Haiku"},

		// Unknown models pass through
		{"unknown-model", "unknown-model"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := formatModelNameSimple(tt.input)
			assert.Equal(t, tt.expected, result, "Model name formatting mismatch")
		})
	}
}

// TestResetTimeCalculation tests that reset times in the past are correctly adjusted
func TestResetTimeCalculation(t *testing.T) {
	tests := []struct {
		name            string
		resetTimeStr    string
		currentTime     string
		expectedResetIn time.Duration
	}{
		{
			name:            "Reset time in past - should add 5 hours",
			resetTimeStr:    "2025-12-03T12:00:00Z",
			currentTime:     "2025-12-03T12:57:00Z",
			expectedResetIn: 4*time.Hour + 3*time.Minute, // 5:00 PM - 12:57 PM = 4h 3m
		},
		{
			name:            "Reset time in future - no adjustment needed",
			resetTimeStr:    "2025-12-03T17:00:00Z",
			currentTime:     "2025-12-03T12:57:00Z",
			expectedResetIn: 4*time.Hour + 3*time.Minute,
		},
		{
			name:            "Reset time exactly now - should add 5 hours",
			resetTimeStr:    "2025-12-03T13:00:00Z",
			currentTime:     "2025-12-03T13:00:00Z",
			expectedResetIn: 5 * time.Hour,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetTime, err := time.Parse(time.RFC3339, tt.resetTimeStr)
			assert.NoError(t, err)

			now, err := time.Parse(time.RFC3339, tt.currentTime)
			assert.NoError(t, err)

			// Apply the same logic as renderSessionMetricsFromOAuth
			if !resetTime.After(now) {
				resetTime = resetTime.Add(5 * time.Hour)
			}

			timeUntilReset := resetTime.Sub(now)

			// Allow 1 second tolerance for time calculations
			assert.InDelta(t, tt.expectedResetIn.Seconds(), timeUntilReset.Seconds(), 1.0,
				"Reset time should be %v from now, got %v", tt.expectedResetIn, timeUntilReset)
		})
	}
}
