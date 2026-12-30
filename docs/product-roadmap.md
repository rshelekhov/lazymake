# Product roadmap

lazymake helps you understand a Makefile before running a target, then repeat trusted workflows from the terminal. There is no fixed release schedule.

## v0.6.0 · Static inspection

**Implemented on `main`.** The [changelog](../CHANGELOG.md) covers the changes since v0.5.0. Check [GitHub Releases](https://github.com/rshelekhov/lazymake/releases) for published builds.

| Task | What works today | Merged in |
| --- | --- | --- |
| Discover targets | [`lazymake list`](guides/list.md) returns names and descriptions. JSON also includes recognized prerequisites and pattern rules. | [#52](https://github.com/rshelekhov/lazymake/pull/52) |
| Review one target | [`lazymake explain <target>`](guides/explain.md) traces dependencies, shows recipes and reports safety findings in prerequisites. | [#53](https://github.com/rshelekhov/lazymake/pull/53) |
| Check a whole file | [`lazymake check`](guides/check.md) reports findings with line numbers. CI can distinguish a policy failure from an analysis error. | [#54](https://github.com/rshelekhov/lazymake/pull/54) |
| Recognize more risky commands | Four new [safety rules](features/safety-features.md) cover DigitalOcean, InfluxDB, Composer, Subversion and Mercurial. | [#51](https://github.com/rshelekhov/lazymake/pull/51) |

All three commands inspect one file without invoking Make or running a shell. They support text and versioned JSON. `explain` and `check` report limitations such as unresolved variables and skipped includes. They use the built-in rules even when a project disables TUI warnings.

### Release checks

- Run the documented examples on a fresh build without a terminal or Make in the search path.
- Verify that scripts can parse each JSON report and distinguish `check` exit codes `0`, `1` and `2`.
- Test the interactive browser separately in a trusted project, including confirmation before a critical operation.

## Next priorities

These are candidates for focused contributions. They have no assigned release dates.

| Area | Useful next step | How to tell it works |
| --- | --- | --- |
| Makefile compatibility | Collect small examples of includes, conditionals, pattern rules and target-specific variables that lead to missing or unexpected results. | Each fixture records the expected targets, dependencies and diagnostics. Regressions fail in CI. |
| Interactive execution | Extend the [TUI test coverage in #34](https://github.com/rshelekhov/lazymake/issues/34) for run parameters, dry runs, cancellation and confirmations. | Tests verify which operations start and when history, exports and shell integration stay untouched. |
| Safety rules | Add focused patterns and tests through [#9](https://github.com/rshelekhov/lazymake/issues/9). | Tests cover destructive examples, similar harmless commands and the severity shown to the user. |

## Ideas for later

- **Code review.** Explore SARIF output for `check` so code scanning tools can point reviewers to the matching rule and source line. Keep sensitive recipe text out of shared reports by default.
- **Parser feedback.** Show where the interactive graph is incomplete. Evaluate Make metadata only for explicitly trusted workflows. Static inspection must remain independent of Make.
- **Sharing.** Export dependency graphs as DOT or Mermaid, share command previews and let teams exchange presets without embedding local secrets.
- **Run history.** Compare consecutive runs, highlight duration changes, and group targets by recent failures or usage.

The [issue drafts](github-issues-backlog.md) contain more detailed acceptance criteria. For a parser issue, a minimal Makefile and the expected output are especially helpful.

## Previously released

[v0.5.0](https://github.com/rshelekhov/lazymake/releases/tag/v0.5.0) added TUI dry runs, execution parameters, saved presets, reruns, pattern-rule prompts and Nix support. Its `--dry-run` mode uses `make -n` and belongs in a trusted project.
