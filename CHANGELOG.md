# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/).

## [Unreleased]

### Added

- Smolspec and task plan for compact single-line dashboard view mode (`--view compact`)
- `ViewModeCompact` constant and `--view compact` CLI flag with validation
- Compact view case in `View()` render switch with stub `RenderDashboardCompact`
- `RenderDashboardCompact` implementation: single-line dashboard with session %, weekly %, per-model breakdown, burn rate, reset time, prediction, alerts, and stale detection
- `TestRenderDashboardCompact` with 8 table-driven test cases covering OAuth, JSONL, alerts, stale data, and edge cases
