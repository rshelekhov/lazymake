# GitHub issue drafts

See the [roadmap](product-roadmap.md) for current priorities. These draft numbers are local to this document. They carry no release commitment.

## Interactive execution

Drafts 1–4 shipped in [v0.5.0](https://github.com/rshelekhov/lazymake/releases/tag/v0.5.0). They covered dry runs, run parameters, saved presets and repeating the last execution.

### 5) Add TUI flow tests for execution modes and side effects

Follow the existing [issue #34](https://github.com/rshelekhov/lazymake/issues/34) for this work.

- Labels: `testing`, `area:tui`, `priority:P1`

### Summary
Add automated tests for the most important execution flows, especially around dry-run and parameterized runs.

### Why this matters
Execution behavior is now central product logic. It should not rely only on manual testing.

### Acceptance Criteria
- Tests cover normal run, dry-run, cancel, and dangerous-target confirmation flows.
- Tests verify side effects are skipped when expected.
- Test structure makes future execution features easier to add safely.

### Dependencies
- Dry-run
- Interactive execution parameters

## Compatibility

### 6) Explore optional Make metadata for trusted projects

- Labels: `enhancement`, `area:parser`, `priority:P0`

### Summary
Explore using Make metadata in the interactive browser with explicit opt-in for trusted projects. Keep `list`, `explain` and `check` fully static.

### Why this matters
Parser accuracy is the biggest adoption ceiling for more complex or mature repositories.

### Acceptance Criteria
- Parser resolves more real-world targets and dependencies than the current static-only approach.
- Fallback path exists when `make` metadata inspection fails.
- Performance remains acceptable on medium and large Makefiles.
- The trust model is documented.

### Dependencies
- None

### 7) Add compatibility fixture suite for complex Makefiles

- Labels: `testing`, `area:parser`, `priority:P1`

### Summary
Create a fixture-based compatibility test suite from real Makefile patterns.

### Why this matters
Parser work needs product-level regression protection, not only unit-level correctness.

### Acceptance Criteria
- Fixtures include `include`, conditionals, pattern rules, and target-specific variables.
- Expected target and dependency snapshots are versioned in tests.
- CI runs the fixture suite on parser changes.
- Failures show useful diffs.

### Dependencies
- None. The fixtures can document current limitations before the parser changes.

### 8) Surface parser confidence and unsupported constructs in the UI

- Labels: `enhancement`, `area:parser`, `area:tui`, `priority:P1`

### Summary
Make parser uncertainty visible instead of silently presenting incomplete information as fully trusted.

### Why this matters
Trust is product-critical. Clear warnings are better than polished but misleading output.

### Acceptance Criteria
- UI can show when parsing is partial, degraded, or metadata-assisted.
- Unsupported constructs produce understandable hints.
- Warnings do not block normal workflows unless execution would be misleading.

### Dependencies
- Compatibility fixtures

### 9) Improve support for included and generated Makefiles

- Labels: `enhancement`, `area:parser`, `priority:P1`

### Summary
Improve discovery and modeling of targets that come from included files or generated Makefile fragments.

### Why this matters
This is a common source of "missing target" confusion in real projects.

### Acceptance Criteria
- Included files are represented more accurately in parsing results.
- Generated or external dependencies degrade gracefully when full resolution is impossible.
- Docs explain supported and unsupported cases.

### Dependencies
- Compatibility fixtures

## Team and CI workflows

### 10) Export dependency graphs to DOT and Mermaid

- Labels: `enhancement`, `area:graph`, `priority:P1`

### Summary
Add graph export formats that teams can reuse in docs, PRs, and CI artifacts.

### Why this matters
It extends lazymake beyond the local TUI and strengthens onboarding and architecture communication.

### Acceptance Criteria
- Export graph to DOT format.
- Export graph to Mermaid format.
- Exports include cycle and missing dependency annotations where relevant.
- CLI and documentation are included.

### Dependencies
- None

### 11) Extend machine-readable output for variables and graphs

- Labels: `enhancement`, `area:cli`, `area:parser`, `priority:P1`

### Summary
[`list`](guides/list.md) already exposes target metadata and [`explain`](guides/explain.md) exposes the reachable dependency graph. Explore additional static variable and graph metadata for scripts.

### Why this matters
Teams should be able to use lazymake in scripts, docs generation, and CI checks.

### Acceptance Criteria
- Existing version 1 JSON consumers continue to work.
- Graph output distinguishes declared names from unresolved prerequisites.
- Variable metadata stays literal and excludes process environment values.

### Dependencies
- Compatibility fixtures

### 12) Add preset import/export for team sharing

- Labels: `enhancement`, `area:tui`, `area:history`, `priority:P2`

### Summary
Allow presets to be shared across teammates or checked into project-level configuration.

### Why this matters
This turns personal convenience into team workflow standardization.

### Acceptance Criteria
- Presets can be exported and imported in a documented format.
- Team-shared presets can coexist with personal presets.
- Merge and override behavior is explicit.

### Dependencies
- Saved run presets

## Run history and performance

### 13) Add run diff between current and previous executions

- Labels: `enhancement`, `area:history`, `area:tui`, `priority:P1`

### Summary
Help users compare the latest run with the previous one, including parameters, duration, and output changes.

### Why this matters
This is a practical debugging feature that increases the value of historical data.

### Acceptance Criteria
- User can compare at least the two most recent executions of a target.
- Diff highlights parameter changes and major output changes.
- Works for both successful and failed runs.

### Dependencies
- Parameterized execution

### 14) Add richer performance insights and bottleneck hints

- Labels: `enhancement`, `area:history`, `area:graph`, `priority:P2`

### Summary
Use historical and graph data to surface slow targets, likely bottlenecks, and parallelization opportunities.

### Why this matters
lazymake already stores useful execution context; the next step is to convert it into guidance.

### Acceptance Criteria
- UI can identify consistently slow targets.
- Product can point out possible parallelism or critical-path bottlenecks.
- Insights are visible but non-intrusive.

### Dependencies
- Compatibility fixtures
- Stable execution history

### 15) Add smart target grouping based on usage and risk

- Labels: `enhancement`, `area:tui`, `priority:P2`

### Summary
Group targets dynamically by signals such as frequent use, danger level, recent failure, or regression risk.

### Why this matters
This makes the product feel more adaptive without changing the underlying Makefile model.

### Acceptance Criteria
- User can browse grouped views such as recent, risky, slow, or failed.
- Grouping logic is understandable and does not hide targets.
- Default view remains simple for new users.

### Dependencies
- Stable history and performance data
