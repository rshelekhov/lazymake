# Changelog

All notable changes to the lazymake project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.0] - 2026-12-30

The focus of v0.6.0 is Makefile inspection from the command line. The three commands below work without Make or a terminal, never run recipes and support versioned JSON with `--json`.

### Added

- [`lazymake list`](docs/guides/list.md) prints target names and descriptions. JSON includes recognized prerequisites and pattern rules (#52).
- [`lazymake explain <target>`](docs/guides/explain.md) shows a target's dependency tree, recipes, safety findings and analysis limitations (#53).
- [`lazymake check`](docs/guides/check.md) scans all recognized recipes in one file and reports findings with line numbers. Use `--fail-on` to set the CI threshold. Exit code `2` signals a threshold failure and `1` signals an error (#54).
- Four new [built-in safety rules](docs/features/safety-features.md) cover DigitalOcean, InfluxDB, Composer, Subversion and Mercurial. DigitalOcean and InfluxDB deletions keep critical severity regardless of target name or flags (#51).

### Changed

- The project welcomes bug fixes, safety improvements and focused contributions again. There is no fixed release schedule.
- Homebrew and Linux package descriptions cover both CLI inspection and the terminal UI. The release workflow updates the existing tap formula from the macOS and Linux archives.

### Fixed

- `lazymake --version` and `lazymake -v` print the build version without opening the interactive browser or reading project configuration.
- Inline recipes following `;` are kept separate from target descriptions and dependencies.

## [0.5.0] - 2026-11-13

Feature development paused at the time of this release.

### Added

- Dry-run mode (#38): preview target execution via `make -n` without running the recipe. Activate session-wide via the `--dry-run` CLI flag or `dry_run: true` in `.lazymake.yaml`. CLI flag overrides the config. Dangerous-target confirmation still fires; history, exports, and shell integration entries are skipped. A `DRY-RUN` badge in the status bar and `make -n` in the executing/output headers indicate the active mode.
- Interactive execution parameters (#37): press `e` on a target in the list to open a pre-run form for setting per-execution environment variables (`KEY=value` pairs, quoted values supported) and make flags (e.g. `-j4 -k --always-make`). Tab toggles focus between the two fields, Enter runs, Esc cancels without side effects. Parameters are echoed in the executing/output header and recorded in history and export entries. Dangerous targets still go through confirmation after the form. The last-used parameters per target are remembered for the current session.
- Rerun last execution (#36): press `ctrl+r` on a target in the list to repeat its most recent run with the same environment variables and make flags. A full-screen confirmation shows the equivalent `make` command before execution starts. Survives restarts because the previous parameters are read from `history.json` (not in-memory session state). If the target is critical-dangerous, the safety details are embedded into the rerun confirmation so the user only confirms once. Independent of `R` (rerun last preset, #35): `R` runs the last-used named preset, `ctrl+r` repeats the actual last execution regardless of whether it used a preset.
- Saved run presets (#35): save the env vars and make flags from the params form as a named preset with `ctrl+s`, and load one back with `ctrl+p`. Press `p` on a target to open the presets picker (Enter runs, `e` edits, `d` deletes) and `R` to rerun the last-used preset. Presets are stored per Makefile in `presets.json` in the user cache directory.
- Pattern rule targets (#49): targets like `build-%` or `%.o` are marked with `[pattern]` in the list. Enter, `e` or `p` on one first asks for the stem, with a live `make build-foo` preview, then continues through the usual flow (safety confirmation, params, presets, history). The last stem per pattern is remembered for the session.
- Nix flake (#45): `nix run github:rshelekhov/lazymake` and `nix profile install github:rshelekhov/lazymake`.

### Changed

- Unified status bar across all views (#48): the list view shows a short hint (`enter: run • /: filter • ?: keys • q: quit`), and the full shortcut reference moved to a keymap view opened with `?`.
- `executor.ExecuteStreaming` now takes an `ExecutionOptions` struct instead of a `dryRun bool`. Callers outside the TUI must migrate to the new signature.

### Fixed

- Release and `make build` binaries recorded `lazymake_version: dev` in export records; the version is now injected into `version.Version` at build time (#47)

## [0.4.1] - 2026-03-27

### Fixed

- Prevent default Makefile target from executing on startup — `make --print-data-base` was running the default target as a side effect during variable expansion (#29)

## [0.4.0] - 2026-02-20

### Added

- Fish shell history integration: auto-detection, native `- cmd:` / `when:` format, timestamp support via `include_timestamp`
- Support `{makefile}` and `{dir}` template variables in `shell_integration.format_template`
- Honor `shell_integration.include_timestamp` in runtime behavior: when `false`, always writes plain history entries even if zsh extended history format is detected
- Size-based export rotation via `export.max_file_size_mb` — files exceeding the limit are removed during rotation (previously the config field existed but was never used)
- Regression tests for config defaults parity between code and docs

### Changed

- Unified config merge behavior for `export`, `shell_integration`, and `safety` sections: global (`~/.lazymake.yaml`) and project (`.lazymake.yaml`) configs are now merged consistently — scalars use project-overrides-global, string slices are unioned and deduplicated, struct slices (e.g. `custom_rules`) are appended
- Safety config loading moved from `internal/safety` to centralized `config` package; `Config.Safety` field added to main config struct

### Fixed

- Documentation now matches code defaults for export rotation fields (`max_file_size_mb`, `max_files`, `keep_days` all default to `0`/disabled, not `10`/`50`/`30`)
- Safety rules count updated from 11 to 36 in all docs; complete rule list added
- `makefile` config default documented as auto-detect (`GNUmakefile` → `makefile` → `Makefile`) instead of hardcoded `"Makefile"`
- Config merging docs expanded to cover all sections (`safety`, `export`, `shell_integration`), not just `safety`

## [0.3.0] - 2026-01-24

### Added

- Real-time streaming output during target execution (#20)
- Viewport for live output display with auto-scroll
- Keyboard navigation during execution (j/k scroll, ctrl+d/u half-page, g/G top/bottom)
- Cancel running execution with ctrl+c
- Example Makefile for testing streaming output (examples/streaming.mk)

### Fixed

- Skip define...endef blocks in Makefile parser (#21)

## [0.2.0] - 2026-01-10

### Added

- Contributor Covenant Code of Conduct
- 14 new dangerous command patterns to safety checker (AWS, Docker, Git, npm operations)
- Additional dangerous command patterns for improved safety detection
- Critical descriptions to safety rules for better user awareness
- Recipe matching to aws-s3-delete rule test case

### Changed

- Use GNU make order of makefiles for better compatibility
- Enhanced safety rules and tests with refined test cases
- Updated padding and border color in UI

### Fixed

- Use correct makefile path when executing make commands (#17)

## [0.1.0] - 2025-12-22

Initial release of lazymake - an interactive TUI for Makefiles.

### Added

- Interactive terminal UI for browsing Makefiles
- Target listing and execution
- Dependency graph visualization
- Variable inspection
- Safety checker for dangerous commands
- Support for multiple Makefile formats
- Keyboard shortcuts and navigation
- Search functionality
