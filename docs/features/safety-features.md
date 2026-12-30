# Safety Features: Preventing Accidental Disasters

The interactive browser detects dangerous patterns and asks for confirmation
before executing critical targets. You can also inspect recipes without running Make.

## Static checks for developers and CI

Use [`lazymake explain deploy`](../guides/explain.md) for a target and its
prerequisites. [`lazymake check -f Makefile`](../guides/check.md) checks all
recognized recipes in one file, including unreachable targets. Both commands
use the built-in rules and context adjustments below. They run without
prompting for confirmation or executing recipes.

`check` reports each matching rule with its owner, source line and command.
It exits with `2` for critical findings by default, `1` on error and `0` otherwise.
`--fail-on warning` also fails on warnings. `--fail-on none` keeps the full report
and disables threshold failures. See the [CI example](../guides/check.md#github-actions)
for a way to log only counts. **Matched recipes may contain secrets.**

Review diagnostics for skipped includes, unexpanded expressions and other
limitations. An empty set of matches cannot establish that a target is safe to run.

## Visual Indicators

Targets are marked with colored circle indicators based on danger level:

```
RECENT
○  deploy-prod      Deploy to production         (yellow - Warning)
○  clean            Clean build artifacts        (yellow - Warning)
──────────────────────────────────────────────
ALL TARGETS
   build            Build the application
○  nuke-db          Drop production database     (red - Critical)
○  docker-clean     Clean Docker resources       (blue - Info)
```

- **○ Critical (red)**: Commands that can cause irreversible damage (requires confirmation)
- **○ Warning (yellow)**: Commands with potential side effects (executes immediately)
- **○ Info (blue)**: Informational warnings about best practices
- **No indicator**: No matching safety rule

## Two-Column Layout

The interface shows exactly what will execute:

```
┌─────────────────────┬────────────────────────────────────────┐
│ RECENT              │ Recipe Preview                         │
│ > ○ deploy-prod     │                                        │
│   ○ clean           │ deploy-prod:                           │
│                     │   kubectl apply -f k8s/prod/           │
│ ───────────────     │   terraform apply -var-file=prod.tfvars│
│ ALL TARGETS         │                                        │
│   build             │ ─────────────────────────────────────  │
│   test              │                                        │
│                     │ ┌─────────────────────────────────┐    │
│                     │ │ ○ Warning deployment-commands   │    │
│                     │ │                                 │    │
│                     │ │ Matched: terraform apply ...    │    │
│                     │ │                                 │    │
│                     │ │ Deploys infrastructure changes  │    │
│                     │ │                                 │    │
│                     │ │ ℹ Verify target environment     │    │
│                     │ └─────────────────────────────────┘    │
└─────────────────────┴────────────────────────────────────────┘
│ 12 targets • 2 dangerous • 1 critical  enter: run • ?: help  │
└──────────────────────────────────────────────────────────────┘
```

**Left column**: Target list with colored circle indicators
**Right column**: Recipe commands + safety warnings in bordered boxes
**Bottom**: Stats with separate counts for dangerous/critical targets

## Confirmation Dialog

Critical commands show a prominent warning dialog:

```
╔════════════════════════════════════════════════════════╗
║                                                        ║
║     ○ CRITICAL COMMAND WARNING                         ║
║                                                        ║
║     Target: nuke-db                                    ║
║                                                        ║
║     ○ Critical database-drop                           ║
║     Command: psql -c 'DROP DATABASE production;'       ║
║                                                        ║
║     Drops databases or truncates tables. This causes   ║
║     permanent data loss.                               ║
║                                                        ║
║     ℹ Always backup before destructive database        ║
║        operations. Verify database name.               ║
║                                                        ║
║     [Enter] Continue Anyway     [Esc] Cancel           ║
║                                                        ║
╚════════════════════════════════════════════════════════╝
```

- Press `Esc` to cancel safely
- Press `Enter` to proceed with execution

## Built-in Dangerous Patterns (40 rules)

### Critical (○ red + Confirmation Required)

*System-wide destructive operations:*
- **rm-rf-root**: Recursive deletion of system paths (`rm -rf /`, `sudo rm -rf`)
- **disk-wipe**: Disk formatting or block device writes (`dd`, `mkfs`)
- **database-drop**: Database/table deletion (`DROP DATABASE`, `TRUNCATE TABLE`)
- **git-force-push**: Force pushing to repositories (`git push -f`)
- **terraform-destroy**: Infrastructure destruction (`terraform destroy`)
- **kubectl-delete**: Kubernetes resource deletion (`kubectl delete namespace`)

*Cloud infrastructure destruction:*
- **aws-s3-delete**: AWS S3 bucket/object deletion (`aws s3 rm --recursive`)
- **cloud-instance-terminate**: Cloud compute instance termination (AWS, GCP, Azure)
- **curl-pipe-shell**: Piping remote content to shell (`curl ... | sh`)
- **aws-destructive**: AWS resource destruction (CloudFormation, EC2, RDS)
- **gcp-destructive**: GCP resource destruction (projects, instances, Cloud SQL)
- **azure-destructive**: Azure resource destruction (resource groups, VMs, SQL)
- **heroku-destructive**: Heroku app/addon destruction
- **digitalocean-destructive** — Deleting DigitalOcean Droplets, Kubernetes clusters or database clusters, including aliases such as `doctl compute droplet rm`

*Database operations:*
- **redis-flush**: Redis FLUSHALL/FLUSHDB
- **cassandra-drop**: Cassandra keyspace/table deletion
- **influxdb-delete** — Deleting points with `influx delete` or entire buckets with `influx bucket delete`

*System operations:*
- **crontab-remove**: Removing all cron jobs (`crontab -r`)
- **iptables-flush**: Flushing all firewall rules

### Warning (○ yellow)

*Project-level destructive operations:*
- **docker-system-prune**: Docker cleanup operations
- **git-reset-hard**: Discarding uncommitted changes
- **npm-uninstall-all**: Removing all Node.js dependencies
- **package-remove**: System package removal
- **chmod-777**: Overly permissive file permissions
- **firewall-flush**: Firewall rule removal
- **process-kill-force**: Force killing processes (SIGKILL)
- **helm-delete**: Helm release deletion
- **ssh-key-delete**: SSH key/config deletion
- **env-file-overwrite**: Environment file overwriting

*Version control:*
- **git-branch-delete-force**: Force deleting git branches
- **git-reflog-expire**: Expiring reflog/pruning objects
- **svn-hg-destructive** — Deleting Subversion paths with `svn delete` or stripping Mercurial changesets with `hg strip`

*Container orchestration:*
- **docker-swarm-destructive**: Docker swarm stack/service removal
- **podman-system-reset**: Podman system reset

*Package managers:*
- **pip-uninstall-all**: Python package uninstall
- **go-clean-modcache**: Go module cache cleanup
- **composer-global-remove** — Removing globally installed PHP packages with `composer global remove`

*Critical services & deployment:*
- **systemctl-critical-services**: Stopping critical system services
- **killall-force**: Force killing all processes by name
- **deployment-commands**: Deployment operations (`kubectl apply`, `terraform apply`)

### Info (○ blue)

- Informational warnings about commands that may have side effects but are generally safe
- Clean targets with destructive commands are typically downgraded to Info level

## Context-Aware Detection

The `digitalocean-destructive` and `influxdb-delete` rules stay critical whenever they match. Even a target named `delete-bucket` requires confirmation. In `influx bucket delete -i ID`, `-i` selects a bucket by ID.

Other rules can change severity based on the target name and command flags.

**Clean targets** (downgraded severity):
```makefile
clean:  ## Clean build artifacts
	rm -rf build/  # Warning instead of Critical
```

**Database/production clean targets** (severity NOT downgraded):
```makefile
nuke-db:  ## Drop production database
	psql -c 'DROP DATABASE production;'  # Critical (not downgraded despite "nuke" keyword)
```

**Interactive flags** can lower severity for a simple command. In a pipeline
or command chain, a flag such as `grep -i` can belong to a different command,
so the checker skips this adjustment.

```makefile
dangerous-op:
	rm -rfi build/  # Warning instead of Critical (has -i flag)
```

**Development targets** (downgraded for non-prod):
```makefile
test-cleanup:
	terraform destroy  # Warning instead of Critical (test target)
```

## Configuration

These settings apply to the interactive browser. `explain` and `check` always
use all built-in rules. They ignore project and global `safety.enabled`,
`exclude_targets`, `enabled_rules` and `custom_rules`. Use `-f Makefile` in CI
to bypass configuration entirely, including the project’s choice of file.

Create `.lazymake.yaml` in your project or home directory:

```yaml
safety:
  # Master switch (default: true)
  enabled: true

  # Exclude specific targets from ALL checks
  exclude_targets:
    - clean
    - distclean
    - reset-dev-db

  # Enable only specific built-in rules (omit to enable all)
  enabled_rules:
    - rm-rf-root
    - database-drop
    - git-force-push
    - terraform-destroy
    - kubectl-delete

  # Add custom rules
  custom_rules:
    - id: "prod-deploy"
      severity: critical  # critical, warning, or info
      patterns:
        - "kubectl apply.*production"
        - "terraform apply.*prod"
      description: "Deploying to production environment"
      suggestion: "Verify environment and get team approval"
```

**Configuration merging**:
- Settings from `~/.lazymake.yaml` (global) and `./.lazymake.yaml` (project) are merged
- `enabled`: project overrides global
- `enabled_rules`, `exclude_targets`, `custom_rules`: union of both

## Disabling Safety Checks

**Globally** (in `~/.lazymake.yaml`):
```yaml
safety:
  enabled: false
```

**Per-project** (in `./.lazymake.yaml`):
```yaml
safety:
  enabled: false
```

**Per-target** (exclude specific targets):
```yaml
safety:
  exclude_targets:
    - my-dangerous-but-safe-target
    - another-excluded-target
```

## Why Default-Enabled?

Safety checks are enabled by default because:
1. **Protect newcomers**: Developers new to a project are most at risk
2. **Non-intrusive**: Visual indicators don't block workflow
3. **Easy to disable**: One config line turns it off if unwanted
4. **Better safe than sorry**: Confirmation dialogs take 1 second; data recovery takes hours

## Dry-Run Mode

In a trusted project, use dry-run mode to preview a cleanup or deployment
target. The TUI invokes `make -n` for each selected target.

For an unfamiliar repository, start with [`lazymake list`](../guides/list.md)
or `lazymake list --json`. Both inspect the Makefile without invoking Make.

**Activate via CLI:**

```bash
lazymake --dry-run
```

**Activate via config (`./.lazymake.yaml` or `~/.lazymake.yaml`):**

```yaml
dry_run: true
```

The CLI flag takes precedence over the config field, so `lazymake --dry-run=false` re-enables normal execution even when the config has `dry_run: true`.

**What dry-run does:**

- Invokes `make -n <target>` instead of `make <target>`
- Prints the fully-expanded recipe commands (variables resolved, includes followed)
- Propagates `-n` to recursive sub-makes via `MAKEFLAGS`
- Does **not** record the run in execution history
- Does **not** write to the export directory
- Does **not** add an entry to your shell history

**Visual indicators:**

A bold `DRY-RUN` badge appears at the left of the status bar in the target list, and the executing/output views show `make -n <target>` instead of `make <target>` so you can see exactly what was invoked.

**Interaction with safety confirmation:**

Dangerous targets still display the confirmation dialog before a dry run.
Make can evaluate `$(shell ...)` while reading the file, including during
TUI variable expansion before you select a target.

**When to use it:**

- Verifying that variables expand to the values you expect before a real run
- Sanity-checking a deployment or migration target before committing to it
- Onboarding teammates by walking them through what each target actually does

## Real-World Scenarios

**Scenario 1: New developer runs `make clean`**
```
○ clean  # Yellow warning indicator shown
# Recipe preview shows: rm -rf build/
# Executes immediately (warning-level, clean target)
```

**Scenario 2: Accidentally select `make nuke-prod-db`**
```
○ nuke-prod-db  # Red critical indicator shown
# Presses Enter
# Confirmation dialog appears with full warning in bordered box
# Presses Esc to cancel safely
```

**Scenario 3: Experienced dev working on deployment**
```yaml
# .lazymake.yaml
safety:
  exclude_targets:
    - deploy-prod
    - deploy-staging
```

---

[← Back to Documentation](../README.md) | [← Back to Main README](../../README.md)
