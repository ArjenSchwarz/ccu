# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/).

## [Unreleased]

### Added

- Compact single-line dashboard view mode (`--view compact`) for small terminal panes and tmux splits
- Grouped segment layout: `Session: 45% → 5PM (🔮 ~2:15PM) | Weekly: 62% S:88h left → THU 10PM | $2.10/hr`
- Session segment groups percentage, reset time (→), and cost depletion prediction
- Weekly segment shows all-models percentage, Sonnet hours remaining, and weekly depletion prediction or reset time
- Weekly prediction (`🔮`) shown only when usage will hit the limit before the weekly rollover
- Compact time formatting: `5PM`, `2:15PM`, `WED 4PM` for space-efficient display
- Alerts (CRITICAL/WARNING/expiring) appended when triggered
- 21 test cases covering all segments, formatting helpers, weekly prediction, and edge cases

### Fixed

- `compactAlert` now uses pre-computed weekly percentage for alerts in JSONL mode (previously only checked OAuth data, so JSONL weekly >85%/>95% would never trigger WARNING/CRITICAL alerts)
- `compactAlert` uses consistent `now` timestamp from caller instead of calling `time.Now()` independently
- Weekly prediction colour is never green — predicting you'll hit a limit is always concerning (red <12h, orange otherwise)
- Sonnet hours remaining uses correct plan limits (was falling back to Pro/60h due to case-sensitive plan name lookup)
