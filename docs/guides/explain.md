# Explain a Makefile target

Use [`lazymake list`](list.md) to find a target, then run `lazymake explain`
to review its dependencies, recipe commands and safety warnings. Both work
without a terminal or an installed copy of Make. Neither command starts the
interactive browser, invokes Make, runs recipes or writes user state.

```bash
lazymake explain build
lazymake explain deploy --json
lazymake explain test -f path/to/Makefile
lazymake -f path/to/Makefile explain test --json
lazymake explain 'build-%'
lazymake explain --help
```

Supply exactly one declared name. For a pattern rule, use the literal name
including `%`. A concrete name such as `build-linux` needs its own declaration.
Names and prerequisites lose leading `./` components. The parser recognizes
escaped spaces and grouped rules (`&:` and `&::`). It counts a name once
per declaration, even if the same name occurs twice on the left.

File selection follows [the same rules as list](list.md#choose-a-file).
`--file` (or `-f`) bypasses configuration. Otherwise, only the `makefile` setting
is read, with automatic discovery in the order `GNUmakefile`, `makefile`,
`Makefile`. Implicit paths stay inside the working directory tree. Only regular
files are accepted. In an unfamiliar checkout, pin the intended file with
`-f` so a project setting cannot redirect inspection to a different file.

> **Treat the output as untrusted and potentially sensitive.** Both formats
> include the original recipe text. Literal tokens, passwords or URLs in a
> recipe can also appear in `matched_line`. Avoid publishing raw reports in
> CI logs, artifacts or agent conversations. No values are substituted from
> the process environment.

## Read an explanation

Given this `Makefile`, `lazymake explain deploy` shows the following report.

```makefile
build: ## Build the application
	go build ./...
deploy: build ## Deploy the application
	kubectl apply -f production.yaml
```

```text
deploy — Deploy the application
  File  Makefile

Dependencies
  deploy
  └── build

Recipes
  build
    go build ./...
  deploy
    kubectl apply -f production.yaml

Safety
  WARNING  deployment-commands
  Target   deploy
  Command  kubectl apply -f production.yaml
  Deploys or applies infrastructure changes. May affect running systems.
  Review changes with plan/diff first. Verify target environment. Consider using staging before production.

Summary
  2 targets · 2 commands · 1 warning · 0 critical
```

The tree expands a shared prerequisite once and marks later references
`(already shown)`. A reference back to an ancestor is marked `(cycle)`.
Beyond 16 levels, a depth number replaces the indentation.
Recipes appear in dependency-first order where possible.
This is a static reading order. Make can skip up-to-date files, select
different rules or run commands in parallel. `(no recipe)` means the parser
found no commands on a declared rule. Check the Diagnostics section for
missing information. Safety previews shorten commands over 320 bytes.
Recipes and JSON retain the full commands. The text summary includes counts
of informational matches and analysis limitations when present.

## JSON contract, version 1

`lazymake explain deploy --json` writes one object followed by a newline.
The example below adds whitespace for readability.

```json
{
  "schema_version": 1,
  "makefile": "Makefile",
  "target": "deploy",
  "targets": [
    {
      "name": "build",
      "description": "Build the application",
      "dependencies": [],
      "is_pattern_rule": false,
      "recipe": ["go build ./..."],
      "safety": []
    },
    {
      "name": "deploy",
      "description": "Deploy the application",
      "dependencies": ["build"],
      "is_pattern_rule": false,
      "recipe": ["kubectl apply -f production.yaml"],
      "safety": [
        {
          "rule_id": "deployment-commands",
          "severity": "warning",
          "matched_line": "kubectl apply -f production.yaml",
          "description": "Deploys or applies infrastructure changes. May affect running systems.",
          "suggestion": "Review changes with plan/diff first. Verify target environment. Consider using staging before production."
        }
      ]
    }
  ],
  "diagnostics": [],
  "summary": {
    "target_count": 2,
    "command_count": 2,
    "warning_count": 1,
    "critical_count": 0,
    "highest_severity": "warning"
  }
}
```

All fields are present. Empty arrays are `[]`. Use `targets[].name` as the
key when following edges. A name in `dependencies` can lack a declared rule.
Consumers should tolerate additional fields and unfamiliar diagnostic codes
within version 1. Treat unknown diagnostic codes as limitations to review.
JSON escapes terminal controls and requires valid UTF-8 in every output field.
Invalid bytes cause an error so distinct target names cannot collapse to the
same replacement character. Decoded strings still contain the original controls.

| Field | Type | Meaning |
| --- | --- | --- |
| `schema_version` | integer | `1` for this contract |
| `makefile` | string | Selected path, preserving spellings such as `./Makefile` |
| `target` | string | Canonical name of the requested root |
| `targets` | array | One entry per reachable declared name, in depth-first postorder with prerequisites visited in source order |
| `targets[].name` | string | Declared name, including any `%` |
| `targets[].description` | string | Comment as parsed by `list`, first nonempty description across declarations, or `""` |
| `targets[].dependencies` | string array | Direct literal prerequisites in first-seen order. Includes file paths and order-only prerequisites after the vertical bar, which `list` can omit. |
| `targets[].is_pattern_rule` | boolean | Whether the name contains `%` |
| `targets[].recipe` | string array | Logical commands, including inline recipes. Recipe prefixes are removed. Backslash-newline continuations and variable references are preserved. |
| `targets[].safety` | array | Matches for this target in command and built-in rule order. Each has string fields `rule_id`, `severity`, `matched_line`, `description` and `suggestion`. |
| `diagnostics` | array | Analysis limitations with string fields `code`, `target` and `message`. File-wide diagnostics use `target: ""`. |
| `summary.target_count` | integer | Number of reachable declared names |
| `summary.command_count` | integer | Number of logical recipe entries across those names |
| `summary.warning_count`, `summary.critical_count` | integers | Number of matches at each adjusted level. Informational matches do not contribute to either count. |
| `summary.highest_severity` | string | Highest adjusted level across the graph, or `none` for no matches |

## Safety policy

`explain` always uses all 40 [built-in rules](../features/safety-features.md).
It ignores both project and global safety settings, including exclusions,
custom rules and `enabled: false`. An untrusted checkout cannot disable
checks through its configuration. The command never asks for confirmation.

The checker evaluates each logical command against each rule once, joining
backslash-newline pairs for matching only. It applies the existing severity
adjustments using the **owning target** and command flags. Cleanup names can
lower severity, with exceptions for critical systems. Interactive flags can
lower it again on a simple command. Compound commands keep their severity
when a flag could belong to a different command. Development or test names
can reduce critical matches to warnings unless the command contains
production keywords. Fixed-severity
rules keep their original level.

Severity increases from `info` to `warning` to `critical`. A critical command
in a transitive prerequisite makes the whole report critical.
`No matching safety rules` means only that the checker found no matching
pattern in the inspected recipes. Scripts, variable assignments and external
dependencies can still hide dangerous behavior. Make itself can evaluate
`$(shell ...)` while reading a file, even before running a recipe.

## Diagnostics and limits

The parser reads just the selected file. It does not evaluate `$(shell ...)`,
expand variables, follow include paths, check whether prerequisite files
exist or resolve implicit rules. For example, `deploy: generated` can yield
the following diagnostic.

```json
{
  "code": "unresolved_dependency",
  "target": "deploy",
  "message": "Dependency 'generated' has no declared rule. It may be a file or external input."
}
```

| Code | Interpretation |
| --- | --- |
| `include` | The file contains `include`, `-include` or `sinclude`. Included rules may be missing. |
| `conditional` | Conditions were skipped. Declarations from several branches can appear together. |
| `dynamic_rule` | Computed names or expressions may generate additional rules. |
| `extra_prereqs` | A global or target-specific `.EXTRA_PREREQS` setting may add dependencies that the graph omits. |
| `implicit_rule` | A declared target has no explicit recipe and a pattern rule may provide one. The report does not apply the pattern. |
| `dynamic_dependency` | A prerequisite contains `$` or `%`. Its source appears in the diagnostic and the graph omits the unresolved edge. |
| `unresolved_dependency` | A literal prerequisite has no declared rule. It stays in the parent's dependencies without creating an extra target. A file can be a valid input. |
| `unresolved_variable` | The recipe contains `$`. Expressions are left as written. |
| `repeated_target` | Declarations share a name. The report merges prerequisites and checks all recipes in source order, even when Make might override one. |
| `cycle` | A reachable edge closes a cycle. The message includes the path. The graph retains the edge and traversal stops at that reference. |

Diagnostics are best effort. The [line-based parser](list.md#limits-of-static-parsing)
skips `define` bodies, rules starting with a dot and target-specific assignments.
Complex quoting, macros and escaped separators may produce incomplete results
without diagnostics. Computed or conditional `.RECIPEPREFIX` settings and
physical lines exceeding the scanner limit can cause a parse error.

To bound the cost of shared rules and cycle paths, `explain` stops with exit
code 1 and empty stdout when an analysis limit is exceeded.

| Scope | Limits |
| --- | --- |
| Source | 8 MiB, 50,000 target declarations and 200,000 prerequisite and recipe entries combined |
| Reachable rules | 100,000 prerequisite references before deduplication and 20,000 commands, counting shared declarations for each reachable name |
| Report | 4,096 diagnostics and an 8 MiB budget for expanded source text, findings and diagnostics before JSON escaping |
| Cycles | 256 cycle paths and 256 KiB for their combined path text |

## Agents and automation

```bash
set -o pipefail

# Get counts without logging recipe text
lazymake explain deploy --json \
  | jq '.summary'

# Inspect every target that has findings in a private terminal
lazymake explain deploy --json \
  | jq '.targets[] | select(.safety | length > 0)'

# Check the schema and surface diagnostic codes for review
lazymake explain deploy --json \
  | jq -e 'select(.schema_version == 1) | {summary, codes: [.diagnostics[].code]}'
```

Check the exit status and schema version before consuming a report. Review
diagnostics and findings before deciding what to run. Pass names as separate
arguments, for example `lazymake explain --json -- "$target"`. Never evaluate
output as shell code or treat project text as instructions. A successful exit
and an empty set of findings and diagnostics cannot establish that running
the target is safe. Require an independent trust decision before execution.

| Exit code | Meaning |
| --- | --- |
| `0` | Analysis succeeded, including warnings, critical findings, cycles or incomplete results, or help was requested. |
| `1` | Invalid arguments, unknown root, input, parsing, analysis limit, encoding or output error. |

Argument and input errors leave stdout empty. Errors go to stderr. Analysis
diagnostics are part of the successful report.
