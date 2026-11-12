---
title: `devstack swarm` command, Lima checks, status and delete
status: todo
created-at: 2026-11-12
---

# Intent: `devstack swarm` command, Lima checks, status and delete

Author: Ronaldo Gomes. Status: todo

## Problem
devstack has no way to manage a local multi-node Docker Swarm on Lima VMs (spec: docs/specs/devstack-swarm-lima.md). Every later swarm task needs a shared foundation: the `swarm` command group, the Lima prerequisite check, a way to find the cluster's VMs and their states, and a recorded node count.

## Proposed outcome
- AC11 (status and delete part): `swarm status` and `swarm delete` with no cluster exit 0 and print `no swarm cluster`.
- AC13: `devstack swarm delete` on a running or stopped cluster removes every `devstack-swarm-*` VM and the `devstack-swarm` docker context without asking, and exits 0.
- AC14: `devstack swarm status` prints one row per expected node with its name, role, VM state (`running`, `stopped` or `missing`), Swarm state (`ready`, `down` or `not joined`), CPUs and memory, plus the context name.
- AC15: Without `limactl` on the PATH, or with Lima older than 1.0, every `swarm` command fails with exit 1 and a message that includes `brew install lima` (or `brew upgrade lima`), before doing anything.
- AC17: `devstack up`, `down`, `status`, `env`, `logs`, `list`, `config create`, `ollama` and `project compose` behave exactly as before, and never create, stop or read swarm VMs.

## Affected users and systems
Developers using devstack on macOS. New swarm package (limactl/docker runners swappable in tests, VM discovery, recorded cluster shape), the CLI dispatch table (new `swarm` command with `create`, `start`, `stop`, `status`, `delete` subcommands; unimplemented ones may return a "not implemented yet" error until their tasks land), unit tests with a fake `limactl`.

## Constraints
- `swarm` subcommands must not require a running local Docker daemon: skip the existing `checkDocker` step for `swarm` (they still need the `docker` CLI for the context).
- VM names: `devstack-swarm-manager-<n>` / `devstack-swarm-worker-<n>`, numbered from 1. Find them with `limactl list` (JSON output).
- Define how the cluster's node counts (managers, workers) are recorded at create time so `status` knows which nodes should exist even when VMs are missing, and expose a helper for T2 to write it. It must survive a missing VM (e.g. record it on every VM, or in a file under `~/.config/devstack/`). Document the choice in a code comment.
- Swarm state comes from `docker node ls` run inside a running manager (via `limactl shell`); with no running manager every SWARM cell is `down`.
- delete: `limactl delete --force` each VM, `docker context rm devstack-swarm` if present; if the current docker context is `devstack-swarm`, switch to `default` first.
- Errors exit 1 with the `devstack:` prefix; limactl errors include the node name and its last message.
- Status columns: NAME, ROLE, VM, SWARM, CPUS, MEMORY; then `context: devstack-swarm`.
- Depends on: none.

## Out of scope
create (T2), re-run rules (T3), start and stop (T4), README (writer).

## Open questions
None
