<img src="./assets/lazymake-logo.svg" alt="LAZYMAKE" width="600">

</br>

[![CI](https://img.shields.io/github/actions/workflow/status/rshelekhov/lazymake/ci.yml?branch=main&label=CI)](https://github.com/rshelekhov/lazymake/actions/workflows/ci.yml)
[![GitHub release](https://img.shields.io/github/release/rshelekhov/lazymake.svg)](https://github.com/rshelekhov/lazymake/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/rshelekhov/lazymake)](https://goreportcard.com/report/github.com/rshelekhov/lazymake)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![GitHub stars](https://img.shields.io/github/stars/rshelekhov/lazymake?style=social)](https://github.com/rshelekhov/lazymake/stargazers)

Inspect Makefile targets from the command line or browse and run them in a terminal UI.

> [!NOTE]
> **lazymake is feature-frozen.** It works and existing releases remain available, but no new features are planned. Issues and pull requests may go unanswered. If you need something it doesn't do, feel free to fork it — it's MIT-licensed.

<img src="docs/assets/demo.gif" alt="Demo" width="100%" style="max-width: 909px;">

## Quick Start

```bash
# Install
brew install lazymake

# Open the interactive browser in a trusted project
lazymake
```

## What It Does

lazymake provides an interactive interface for Makefiles with:

- **Target browser** with fuzzy search and execution history
- **Dependency graph visualization** showing what runs when you execute a target
- **Variable inspector** for debugging complex variable expansions
- **Syntax highlighting** for recipes (detects Python, Go, shell scripts, etc.)
- **Safety warnings** for destructive commands (configurable)
- **Dry-run mode** (`--dry-run`) — preview commands via `make -n` in a trusted project
- **Interactive execution parameters** — press `e` to set env vars and make flags per run
- **Performance tracking** to identify slow targets


## Why?

In large projects, Makefiles can have dozens or hundreds of targets. Finding the right one means either memorizing names or grepping through the file. This tool gives you a searchable list with descriptions and shows you exactly what will run before you execute anything.

The dependency graph is particularly useful for understanding complex build systems—you can see the full chain of prerequisites, identify bottlenecks, and spot circular dependencies.

## Installation

### Homebrew (macOS/Linux)
```bash
brew install lazymake
```

### Go
```bash
go install github.com/rshelekhov/lazymake/cmd/lazymake@latest
```

## Usage

### Inspect an unfamiliar project

`list`, `explain` and `check` are available in the development version. To try them before the next
release, run `go install ./cmd/lazymake` from the lazymake checkout.

All three commands read the Makefile as text. They never invoke `make`, evaluate
`$(shell ...)` or run recipes. They need no terminal and write no user state.

```bash
set -o pipefail

# Print target names and descriptions in declaration order
lazymake list

# Inspect a specific file
lazymake list --json -f path/to/Makefile
lazymake -f path/to/Makefile list --json
lazymake list --help

# List names for a script or inspect a candidate test target
lazymake list --json | jq -r '.targets[].name'
lazymake list --json | jq '.targets[] | select(.name == "test")'

# Review a target and its statically visible prerequisites
lazymake explain build
lazymake explain deploy --json | jq '.summary, .diagnostics'

# Check every declared recipe, including targets outside the default build
lazymake check
lazymake check -f Makefile --fail-on warning
lazymake check -f Makefile --json --fail-on none | jq '.summary'
```

Use [list](docs/guides/list.md) to discover targets and [explain](docs/guides/explain.md)
to inspect one dependency tree. [Check](docs/guides/check.md) scans a whole file
and reports matching commands with line numbers. All three offer versioned JSON.

`check` exits with **0** below the threshold, **1** on error and **2** at or above
the threshold. The default is `critical`. Use `warning` to include warnings in the
failure policy or `none` for reporting only. All findings remain visible.

`explain` and `check` use all built-in rules and ignore safety configuration.
Pin the intended file with `-f` in CI and review diagnostics for incomplete
coverage. Even a report with zero findings can miss commands. **Recipes can
contain secrets** in both text and JSON. Keep raw reports out of public logs.

### Open the interactive browser

The TUI can invoke `make` to expand variables, even in dry-run mode. Use
`list`, `explain` or `check` for static inspection before trusting a project.

```bash
# Use Makefile in current directory
lazymake

# Specify path
lazymake -f path/to/Makefile

# Preview commands without executing (uses `make -n` under the hood)
lazymake --dry-run
```

### Keyboard shortcuts

- `↑/↓` or `j/k` - Navigate
- `Enter` - Execute selected target
- `e` - Run with env vars and make flags (opens parameters form)
- `g` - Show dependency graph
- `v` - Open variable inspector
- `w` - Switch between Makefiles (workspace picker)
- `/` - Search/filter
- `?` - Help
- `q` - Quit

## Configuration

Optional `.lazymake.yaml` for customization:

```yaml
safety:
  enabled: true
  exclude_targets:
    - clean  # Don't warn about these targets

export:
  enabled: true
  format: json

shell_integration:
  enabled: true
```

Place in `~/.lazymake.yaml` (global) or `./.lazymake.yaml` (project-specific).

See [configuration guide](docs/guides/configuration.md) for all options.

## Makefile Documentation

If your targets have comments starting with `##`, they'll appear as descriptions in the UI:

```makefile
build: ## Build the application
	go build -o bin/app

test: ## Run test suite
	go test ./...
```

This is optional—lazymake works fine without comments.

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

Helps prevent accidental execution of destructive commands. lazymake scans targets for potentially dangerous operations (like `rm -rf`, `DROP DATABASE`, etc.) and prompts for confirmation.

[Full documentation](docs/features/safety-features.md)

### Workspace Management

![Workspace Management](docs/assets/workspace-management.png)

Press `w` to switch between Makefiles in your project. Automatically discovers Makefiles in subdirectories and remembers recent files.

[Full documentation](docs/features/workspace-management.md)

## FAQ

**Does it work with my existing Makefile?**  
Yes. No changes required.

**Which Make implementations are supported?**  
All of them. lazymake parses the file and uses your system's `make` for execution.

**Does it modify my Makefile?**  
No. It's read-only.

**Can I disable safety warnings?**  
In the TUI, add target names to `exclude_targets` in `.lazymake.yaml`.
`explain` and `check` ignore safety overrides and exclusions.

## Contributing

The project is feature-frozen, so new feature PRs are unlikely to be merged. For anything bigger than a small fix, consider forking. See [CONTRIBUTING.md](CONTRIBUTING.md) for the development setup.

## License

MIT - see [LICENSE](LICENSE).

## Acknowledgments

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lipgloss](https://github.com/charmbracelet/lipgloss), [Chroma](https://github.com/alecthomas/chroma), and [Cobra](https://github.com/spf13/cobra).

Inspired by [lazygit](https://github.com/jesseduffield/lazygit) and [lazydocker](https://github.com/jesseduffield/lazydocker).

---

**Made with ❤️ for developers.**
