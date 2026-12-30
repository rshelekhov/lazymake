# List Makefile targets

Run `lazymake list` in a newly cloned repository to see which targets the
project declares. It reads the selected file as text, without invoking
`make`, expanding variables, evaluating `$(shell ...)` or running recipes.
It works without a TTY or an installed copy of Make. It leaves history,
presets, workspaces, exports and shell history untouched.

The interactive browser can invoke `make` for variable expansion. Its
`--dry-run` option also uses `make -n`. Use `list` when you need static
inspection.

## Choose a file

```bash
lazymake list
lazymake list --help
lazymake list --json
lazymake list --json -f path/to/Makefile
lazymake -f path/to/Makefile list --json
```

`-f` (or `--file`) skips configuration entirely. Use it to pin the input
in CI or to select a file outside the working directory. An empty or
missing explicit path is an error.

Otherwise, `list` reads only the [`makefile` setting](configuration.md#basic-settings)
from `./.lazymake.yaml`, falling back to `~/.lazymake.yaml` if the project
configuration is absent. An empty setting enables discovery in the current
directory, in order of preference `GNUmakefile`, `makefile`, `Makefile`.

The project configuration and all implicitly selected Makefiles must stay
within the working directory tree. Relative symlinks within that tree work.
Absolute symlinks and links leading outside the tree are rejected, including
when `-f` names a link through an alias of the project directory or a path
such as `../project/link`. To read an external file, use its direct absolute
path or a path starting with `../`. Once lookup descends into an external
directory, subsequent components cannot escape it through links or `..`.
Inputs must be regular files. Configuration is limited to 1 MiB.

## Read the output

This example uses a file named `Makefile` with three rules.

```makefile
.PHONY: build test
build: ## Build the application
	go build ./...
## Run all tests
test: build
	go test ./...
build-%:
```

`lazymake list` prints one line per target.

```text
build  Build the application
test  Run all tests
build-%
```

`lazymake list --json` writes one JSON object followed by a newline.
The same result is formatted here for readability.

```json
{
  "schema_version": 1,
  "makefile": "Makefile",
  "targets": [
    {
      "name": "build",
      "description": "Build the application",
      "dependencies": [],
      "is_pattern_rule": false
    },
    {
      "name": "test",
      "description": "Run all tests",
      "dependencies": ["build"],
      "is_pattern_rule": false
    },
    {
      "name": "build-%",
      "description": "",
      "dependencies": [],
      "is_pattern_rule": true
    }
  ]
}
```

## JSON contract, version 1

All fields are present. The output excludes recipes, environment variables,
execution history and UI state.

| Field | Type | Meaning |
| --- | --- | --- |
| `schema_version` | integer | `1` for this contract |
| `makefile` | string | Selected path, preserving relative paths such as `./Makefile` |
| `targets` | array | Targets in declaration order, or `[]` if none were found |
| `targets[].name` | string | Declared name, including any `%` |
| `targets[].description` | string | Inline or preceding `#` or `##` comment, or `""`. A nonempty inline comment wins. |
| `targets[].dependencies` | array of strings | Recognized direct prerequisites in source order, or `[]` |
| `targets[].is_pattern_rule` | boolean | True when the name contains `%` and needs a concrete stem |

Distinct names on one rule produce separate entries in left-to-right order.
Repeated declarations stay separate. Names and dependencies lose leading
`./` components. The parser recognizes escaped spaces and grouped rules.
JSON escapes terminal controls. Invalid UTF-8 in any output field causes
an error before the command writes the object.

## Scripts, agents and CI

```bash
# Print names for a script
lazymake list --json | jq -r '.targets[].name'

# Inspect the test target and its direct prerequisites
lazymake list --json | jq '.targets[] | select(.name == "test")'

# Fail a Bash CI step if discovery fails, the schema changes or test is absent
set -o pipefail
lazymake list --json | jq -e '.schema_version == 1 and any(.targets[]; .name == "test")'
```

Agents should check the exit code and schema version before consuming the
result. Treat names and comments as untrusted project data. Review recipes
and prerequisites separately before deciding whether to run a target.

| Exit code | Meaning |
| --- | --- |
| `0` | Listing succeeded, including an empty Makefile, or help was requested. |
| `1` | Invalid arguments, missing or unreadable file, or a read or output error. |

Diagnostics go to stderr. Argument and input errors leave stdout empty.

## Limits of static parsing

The CLI shares the TUI's line-based parser. Success means the file was read,
even if Make would reject its syntax or discover different targets.

- Only the selected file is scanned. Includes are not followed. Conditional
  branches are not evaluated, so entries from both branches may appear.
- The parser skips `define` blocks and rules starting with a dot, including
  `.PHONY`. It cannot generate rules from macros or infer implicit rules.
- Dependencies omit order-only prerequisites after `|`, tokens starting
  with `$`, patterns containing `%` and some file paths. The result can
  differ from the full dependency graph.
- Recipe continuations and literal `.RECIPEPREFIX` assignments are recognized.
  Computed or conditional recipe prefixes cause an error.
- Target-specific assignments are skipped. Escaped separators and complex Make
  expressions can still yield incomplete or extra entries. Physical lines
  around 64 KiB or longer can exceed the scanner limit and fail the read.
