---
title: Project config file and service resolution
status: done
created-at: 2026-11-01
---

# Intent: Project config file and service resolution

Author: Ronaldo Gomes. Status: done

## Problem
Developers need to commit which services a project uses and override ports/versions/credentials (spec: Project config file, Choosing services).

## Proposed outcome
Load an optional `devstack.yaml` from the current folder; validate it; resolve the final service list (CLI args > config file > none-selected signal for the checklist) and per-service effective settings (defaults merged with overrides).
- AC5: Names given on the command line take precedence over the config file.
- AC6: An unknown service name (on the command line or in the config file) makes the command fail before anything starts, listing the unknown name(s) and the valid names.
- AC17 (resolution part): The config file can override host port(s), image version and credentials per service; overridden values appear in `up`, `status` and `env` output.
- AC19: An invalid config file (unreadable, bad syntax, unknown keys, wrong value types) makes the command fail before anything starts, pointing to the problem.

## Affected users and systems
Developer's project config. New config/resolution package + tests.

## Constraints
Consumes T1 catalog types. A YAML parser dependency is acceptable. Expose a resolution function the up/status/env commands call. Depends on: T1.
See tmp/team/handoff.md "Decisions already made".

## Out of scope
Printing the overridden values in command output (T4, T6); interactive checklist (T7).

## Open questions
None
