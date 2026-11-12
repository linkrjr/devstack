---
title: `swarm create` on an existing cluster
status: done
created-at: 2026-11-12
---

# Intent: `swarm create` on an existing cluster

Author: Ronaldo Gomes. Status: done

## Problem
`swarm create` must be safe to re-run: a no-op on a healthy cluster, finish a half-built one, and refuse when the shape differs or VMs are stopped (spec: docs/specs/devstack-swarm-lima.md).

## Proposed outcome
- AC6: Running `swarm create` again on a healthy cluster creates nothing, prints the status and exits 0.
- AC7: If a node VM is missing (deleted by hand, or an earlier create failed partway), `swarm create` creates only the missing VMs, joins them with their original role, and ends with every node `Ready`.
- AC8: `swarm create` with `--managers` or `--workers` different from the existing cluster fails with exit 1, names the existing and requested counts, suggests `devstack swarm delete`, and changes no VM.
- AC9: `swarm create` when any node VM is stopped fails with exit 1, names the stopped nodes, suggests `devstack swarm start`, and changes no VM.

## Affected users and systems
`swarm create` decision logic in the swarm package, unit tests with fake `limactl`/`docker`, a `swarm`-tagged integration test for re-running on a healthy cluster and after deleting one worker VM.

## Constraints
- Order of checks: counts differ → AC8; any VM stopped → AC9; all present, running, all Ready → AC6; else create missing VMs and join every unjoined node → AC7.
- Size flags are ignored for existing VMs.
- A VM that exists but whose node is not in the swarm (or a stale `Down` node entry left by a deleted VM) must end up joined with its original role, without duplicate stale node entries left in `docker node ls` (remove stale `Down` entries for the same hostname).
- If manager-1 itself is missing, handle it: a remaining running manager re-joins it; if no manager survives, fail with an error suggesting `devstack swarm delete`.
- Replaces T2's temporary "cluster already exists" error.
- Depends on: T2.

## Out of scope
start/stop (T4), resizing VMs, scaling.

## Open questions
None
