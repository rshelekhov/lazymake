# lazymake Documentation

This directory contains detailed guides and feature documentation to help you get the most out of lazymake.

## Guides

- [List Makefile Targets](guides/list.md) - Inspect a project without running make and consume versioned JSON in scripts, agents and CI
- [Explain a Makefile Target](guides/explain.md) - Review dependencies, recipes, safety findings and analysis limits in text or JSON
- [Check a Makefile](guides/check.md) - Scan all declared recipes, locate matches by line and set a CI failure threshold
- [Self-Documenting Makefiles](guides/self-documenting-makefiles.md) - Learn how to write Makefiles that document themselves
- [Keyboard Shortcuts Reference](guides/keyboard-shortcuts.md) - Complete keyboard shortcuts for all views
- [Configuration Guide](guides/configuration.md) - Comprehensive configuration options and examples

## Features

- [Dependency Graph Visualization](features/dependency-graphs.md) - Understand build dependencies with interactive graphs
- [Variable Inspector](features/variable-inspector.md) - Inspect and track Makefile variables
- [Syntax Highlighting](features/syntax-highlighting.md) - Automatic syntax highlighting for multi-language recipes
- [Safety Features & Dangerous Command Detection](features/safety-features.md) - Protection against destructive operations
- [Recent History & Smart Search](features/history-search.md) - Fast access to frequently used targets
- [Workspace Management](features/workspace-management.md) - Work with multiple Makefiles across projects
- [Performance Profiling](features/performance-tracking.md) - Track execution times and detect regressions
- [Interactive Execution Parameters](features/execution-parameters.md) - Run a target with custom env vars and make flags
- [Export & Shell Integration](features/export-shell-integration.md) - Export results and integrate with shell history

## Product Planning

- [Product Roadmap](product-roadmap.md) - Recommended product direction, phases, risks, and success metrics
- [GitHub Issues Backlog](github-issues-backlog.md) - Ready-to-create issue drafts grouped by milestone

## Contributing

See [CONTRIBUTING.md](../CONTRIBUTING.md) for contribution guidelines.

## Other Resources

- [Main README](../README.md) - Quick start and overview
- [Example Configuration](./.lazymake.example.yaml) - Fully commented configuration examples
- [Example Makefiles](../examples/)
  - [dangerous.mk](../examples/dangerous.mk) - Demonstration of safety features
  - [highlighting.mk](../examples/highlighting.mk) - Multi-language syntax highlighting examples

---

[← Back to Main README](../README.md)
