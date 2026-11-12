---
title: `devstack swarm start` and `swarm stop`
status: todo
created-at: 2026-11-12
---

# Intent: `devstack swarm start` and `swarm stop`

Author: Ronaldo Gomes. Status: todo

## Problem
Lima VMs do not come back after a Mac reboot, and users want to free memory without losing the cluster (spec: docs/specs/devstack-swarm-lima.md).

## Proposed outcome
- AC10: `devstack swarm stop` stops every node VM. `devstack swarm start` then starts them all, waits until every node is `Ready`, and a service deployed before the stop is running again with its replicas.
- AC11 (stop part): `swarm stop` on an already-stopped cluster, and `swarm stop` with no cluster, exit 0; with no cluster it prints `no swarm cluster`.
- AC12: `swarm start` with no cluster fails with exit 1 and suggests `devstack swarm create`. With some node VMs missing, it starts the existing ones, then fails naming the missing nodes and suggests `devstack swarm create`.
- AC16 (start part): If nodes are not all `Ready` within `--timeout` (default 10m), start fails with exit 1 naming the nodes that are not ready and suggesting `devstack swarm status`; VMs are left as they are.

## Affected users and systems
`swarm start [--timeout 10m]` and `swarm stop` subcommands in the swarm package, reusing T2's wait-for-ready helper; unit tests with fake `limactl`; a `swarm`-tagged integration test stop → start with a service deployed.

## Constraints
- start: managers first, then workers; already-running cluster just prints status, exit 0.
- stop: workers first, managers last. Swarm state, services, volumes and images in the VMs are kept. The docker context stays.
- Depends on: T2.

## Out of scope
create re-run rules (T3), README (writer).

## Open questions
None
