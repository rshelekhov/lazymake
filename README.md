<img src="./assets/lazymake-logo.svg" alt="LAZYMAKE" width="600">

[![CI](https://img.shields.io/github/actions/workflow/status/rshelekhov/lazymake/ci.yml?branch=main&label=CI)](https://github.com/rshelekhov/lazymake/actions/workflows/ci.yml)
[![GitHub release](https://img.shields.io/github/release/rshelekhov/lazymake.svg)](https://github.com/rshelekhov/lazymake/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/rshelekhov/lazymake)](https://goreportcard.com/report/github.com/rshelekhov/lazymake)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![GitHub stars](https://img.shields.io/github/stars/rshelekhov/lazymake?style=social)](https://github.com/rshelekhov/lazymake/stargazers)

**Inspect a Makefile before you run it.** List targets, trace a build through its prerequisites, or check recipes for destructive commands. In a project you trust, open the terminal UI to search, preview and run targets.

> [!NOTE]
> lazymake is maintained in my spare time. Bug fixes, safety improvements, and focused contributions are welcome. There is no fixed release schedule.

## Quick start

| What do you want to do? | Command |
| --- | --- |
| Find available targets and their descriptions | [`lazymake list`](docs/guides/list.md) |
| See what `build` depends on and which commands it contains | [`lazymake explain build`](docs/guides/explain.md) |
| Check a whole Makefile for risky commands, including targets outside the default build | [`lazymake check`](docs/guides/check.md) |
| Browse and run targets interactively | [`lazymake`](#interactive-browser) |

The three inspection commands work without Make or a terminal. They read one file as text, leave variables unexpanded and never run recipes. Each supports [versioned JSON](#scripts-agents-and-ci).

## Installation

For `list`, `explain` and `check`, use **v0.6.0 or later**. To try them before v0.6.0 is available, run `go install ./cmd/lazymake` from a checkout of lazymake’s `main` branch.

| Source | Install |
| --- | --- |
| [Homebrew](https://formulae.brew.sh/formula/lazymake) | `brew install lazymake` |
| Go | `go install github.com/rshelekhov/lazymake/cmd/lazymake@latest` |
| Nix | `nix profile install github:rshelekhov/lazymake` |

You can also download a binary from [GitHub Releases](https://github.com/rshelekhov/lazymake/releases).

## Inspect a Makefile

In an unfamiliar checkout, use `-f` to select the file directly and skip configuration.

```bash
lazymake list -f Makefile
lazymake explain build -f Makefile
lazymake check -f Makefile
```

In this repository's [`examples/dangerous.mk`](examples/dangerous.mk), `build` has no dependency on `nuke-db`. Try `lazymake explain build -f examples/dangerous.mk` to see the build in isolation. Then run `lazymake check -f examples/dangerous.mk`. It exits with code `2` and reports this match among others.

```text
  CRITICAL  database-drop
  nuke-db · line 36
    psql -c 'DROP DATABASE production;'
```

Both commands use all 40 [built-in rules](docs/features/safety-features.md) and ignore safety overrides. Review diagnostics for gaps in coverage. Included files, generated rules and commands inside scripts can hide behavior from static analysis.

## Scripts, agents and CI

Add `--json` to get a single JSON object with `schema_version: 1`. The examples below use Bash and [jq](https://jqlang.org/).

```bash
set -o pipefail

# Find a test target and its direct prerequisites
lazymake list -f Makefile --json | jq '.targets[] | select(.name == "test")'

# Count commands and review analysis limitations for a build
lazymake explain build -f Makefile --json | jq '.summary, .diagnostics'

# Fail CI on warnings or critical findings. Keep recipe text out of the log.
lazymake check -f Makefile --json --fail-on warning \
  | jq '{summary, limitations: (.diagnostics | length)}'
```

By default, `check` fails on critical findings. Use `--fail-on warning` for a stricter policy or `--fail-on none` for reporting only. The threshold never filters the report.

| `check` exit code | Meaning |
| --- | --- |
| `0` | Below the chosen threshold, or reporting only |
| `1` | Invalid arguments or an error reading, analyzing or writing the report |
| `2` | A finding reached the threshold. The report is still available on stdout. |

**Treat reports as untrusted input.** Recipes in `explain` and matching lines in `check` can contain secrets. Keep raw reports out of public logs. See the [GitHub Actions example](docs/guides/check.md#github-actions) for a CI setup.

## Interactive browser

Run `lazymake` in a trusted project, or choose a file with `lazymake -f path/to/Makefile`. The browser can invoke `make` to expand variables. Even `lazymake --dry-run` invokes `make -n`, so use the inspection commands first in unfamiliar projects.

<img src="docs/assets/demo.gif" alt="Browsing Makefile targets and previewing recipes in the lazymake terminal UI" width="100%" style="max-width: 909px;">

### Keyboard shortcuts

| Key | Action |
| --- | --- |
| `↑` / `↓` or `j` / `k` | Move through targets |
| `/` | Search targets |
| `Enter` | Run the selected target |
| `e` | Enter environment variables and Make flags for this run |
| `p` / `R` | Pick a saved preset or rerun the last preset |
| `Ctrl+r` | Review and repeat the most recent run |
| `g` / `v` | View the dependency graph or inspect variables |
| `w` | Switch Makefiles |
| `?` / `q` | Show help or quit |

See the [keyboard reference](docs/guides/keyboard-shortcuts.md), [execution parameters](docs/features/execution-parameters.md) and [performance tracking](docs/features/performance-tracking.md).

## Configuration

Customize the interactive browser with `.lazymake.yaml`. For example, these settings enable JSON exports and shell history integration.

```yaml
safety:
  enabled: true
  exclude_targets:
    - clean  # Skip TUI warnings for this target

export:
  enabled: true
  format: json

shell_integration:
  enabled: true
```

Place in `~/.lazymake.yaml` (global) or `./.lazymake.yaml` (project-specific).

See [configuration guide](docs/guides/configuration.md) for all options.

## Document your targets

Add `##` comments to show descriptions in the browser and in `lazymake list`.

```makefile
build: ## Build the application
	go build -o bin/app

test: ## Run test suite
	go test ./...
```

See [self-documenting Makefiles](docs/guides/self-documenting-makefiles.md) for comment styles and examples.

## Features

### Dependency Graph Visualization

![Dependency Graph](docs/assets/dependency-graph.png)

Press `g` on any target to see its dependency tree with execution order and parallel opportunities. Useful for understanding what `make deploy` actually does.

[Full documentation](docs/features/dependency-graphs.md)

### Variable Inspector

![Variable Inspector](docs/assets/variable-inspector.png)

Press `v` to browse all variables, see their expanded values, and find out which targets use them. Helpful when debugging complex variable substitutions or figuring out where `LDFLAGS` is defined.

[Full documentation](docs/features/variable-inspector.md)

### Dangerous Command Detection

![Safety Features](docs/assets/safety-features.png)

The browser flags risky recipes and asks for confirmation before running a target marked critical.

[Full documentation](docs/features/safety-features.md)

### Workspace Management

![Workspace Management](docs/assets/workspace-management.png)

Press `w` to switch between Makefiles in your project. Automatically discovers Makefiles in subdirectories and remembers recent files.

[Full documentation](docs/features/workspace-management.md)

## FAQ

**Do I need to change my Makefile?**

No. lazymake can read existing targets without special annotations.

**Which version of Make do I need?**

The interactive browser uses the `make` on your PATH. Static inspection works without it. See [parser limits](docs/guides/list.md#limits-of-static-parsing) for constructs that can produce incomplete results.

**Can I disable warnings for a target?**

The TUI honors `safety.exclude_targets` in `.lazymake.yaml`. The `explain` and `check` commands always use the built-in rules. Use `check --fail-on none` for a report without a failing threshold.

## Contributing

Have a Makefile that lazymake reads incorrectly? [Report a bug](https://github.com/rshelekhov/lazymake/issues/new/choose) with a small example and the output you expected. See the [contribution guide](CONTRIBUTING.md) to build the project or add a safety rule, and the [roadmap](docs/product-roadmap.md) for future work.

## License

MIT - see [LICENSE](LICENSE).

## Acknowledgments

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lipgloss](https://github.com/charmbracelet/lipgloss), [Chroma](https://github.com/alecthomas/chroma), and [Cobra](https://github.com/spf13/cobra).

Inspired by [lazygit](https://github.com/jesseduffield/lazygit) and [lazydocker](https://github.com/jesseduffield/lazydocker).

---

**Made with ❤️ for developers.**
