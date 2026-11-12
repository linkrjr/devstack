---
title: `devstack swarm create` builds a new cluster
status: todo
created-at: 2026-11-12
---

# Intent: `devstack swarm create` builds a new cluster

Author: Ronaldo Gomes. Status: todo

## Problem
Developers need one command that creates Lima VMs, installs Docker, forms a Swarm and gives them a docker context (spec: docs/specs/devstack-swarm-lima.md).

## Proposed outcome
- AC1: `devstack swarm create` with no flags creates three VMs (`devstack-swarm-manager-1`, `devstack-swarm-worker-1`, `devstack-swarm-worker-2`), and `docker --context devstack-swarm node ls` then lists 3 nodes, all `Ready`, with exactly one manager (`Leader`).
- AC2: `devstack swarm create --managers 3 --workers 0` creates three manager nodes, all `Ready`, one `Leader` and two `Reachable`.
- AC3: `--managers` other than 1, 3 or 5, `--workers` outside 0-5, `--cpus` below 1, `--memory` below 1GiB or `--disk` below 10GiB fails with exit 1 and a `devstack:` message naming the flag and its allowed values, and no VM is created.
- AC4: After create, a docker context named `devstack-swarm` exists and points at the first manager; the current docker context is the same as before create.
- AC5: A service deployed with `docker --context devstack-swarm service create --publish 8080:80 --replicas 3 nginx` answers on `http://127.0.0.1:8080` from the Mac, and its tasks run on more than one node.
- AC16 (create part): If nodes are not all `Ready` within `--timeout` (default 10m), create fails with exit 1 naming the nodes that are not ready and suggesting `devstack swarm status`; VMs are left as they are.

## Affected users and systems
The swarm package from T1 (Lima VM template generation, create/boot, Docker install, swarm init/join, context, wait-for-ready helper reusable by T4), the `swarm create` subcommand and its flags, unit tests with a fake `limactl`/`docker`, and the first VM integration test in a file with the `swarm` build tag (`go test -tags swarm`), so `-tags integration` never boots VMs.

## Constraints
- Flags and defaults: `--managers 1` (1, 3 or 5), `--workers 2` (0-5), `--cpus 2` (>=1), `--memory 2GiB` (>=1GiB), `--disk 20GiB` (>=10GiB), `--timeout 10m`. Memory/disk accept Lima-style sizes (`2GiB`, `512MiB`). Validate before creating anything.
- VMs: Lima's Ubuntu 24.04 image, rootful Docker Engine at a version pinned as a constant in devstack (same on every node), all VMs on Lima's `user-v2` network. Node hostnames match VM names.
- Port forwarding: only `devstack-swarm-manager-1` forwards guest ports to 127.0.0.1; all other VMs forward nothing (ignore all ports). No host-port clash check.
- Swarm init on manager-1 using its user-v2 address; join other managers as managers and workers as workers.
- Context `devstack-swarm` points at manager-1's Docker socket as forwarded by Lima (e.g. `unix://~/.lima/<vm>/sock/docker.sock`); replace it if it exists; never change the current context.
- Record the node counts using T1's helper.
- `--timeout` limits waiting for nodes Ready; the first-time Ubuntu image download does not count.
- Progress: one line per step per node (`creating devstack-swarm-worker-1`, `joined devstack-swarm-worker-1 as worker`, ...). Then print status and usage hints (`docker --context devstack-swarm node ls`, published ports on 127.0.0.1).
- This task only handles the "no VM exists yet" case; if any `devstack-swarm-*` VM exists, fail with a clear error for now (T3 replaces this).
- Ctrl-C leaves VMs as they are.
- Depends on: T1.

## Out of scope
Re-running create on an existing cluster (T3), start/stop (T4), README (writer).

## Open questions
None
