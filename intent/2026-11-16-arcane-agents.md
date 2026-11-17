---
title: Arcane agents with automatic enrollment
status: todo
created-at: 2026-11-16
---

# Intent: Arcane agents with automatic enrollment

Author: Ronaldo Gomes. Status: todo

## Problem
Without agents Arcane only sees manager-1's containers and images. Every other node needs an agent enrolled automatically (spec: docs/specs/devstack-swarm-arcane.md).

## Proposed outcome
After the Arcane manager answers, create enrolls an Arcane agent on every other node (other managers and all workers) with no UI clicks, and waits within --timeout until each shows connected.
- AC2: After create, Arcane runs as a plain container on `devstack-swarm-manager-1` (not a Swarm service: `docker --context devstack-swarm service ls` lists no Arcane service), and every other node runs an Arcane agent that shows as connected in Arcane, with no clicks in the Arcane UI.
- AC3: In Arcane, the Swarm view lists every node of the cluster, and each node's containers can be listed.
- AC13: If Arcane setup fails during create (image pull fails, Arcane doesn't answer, an agent can't enroll), create exits 1 with a `devstack:` message naming the node and the step that failed and suggesting `devstack swarm create` to finish; the Swarm nodes are left `Ready` and usable. (This task: agent steps — token creation, agent start, enrollment/connection.)

## Affected users and systems
internal/swarm create flow, unit tests with fake runners, `swarm`-tagged VM test.

## Constraints
Decisions in tmp/team/handoff.md. `ghcr.io/getarcaneapp/agent:latest`, `ARCANE_AGENT=true`, `ARCANE_MANAGER_API_URL` (manager-1's address reachable from the other VMs on the Lima user-v2 network, port 3552), `ARCANE_AGENT_TOKEN`, restart policy, Docker socket, data volume. Create the enrollment token through the manager's API with the static admin API key saved by T1 (`X-Api-Key`); find the endpoint in the running manager's /api/openapi.json. If no API exists for it, stop and report the question. Keep the code that enrolls one node reusable — T5 calls it for recreated nodes. Depends on: T1.

## Out of scope
Status column (T4), re-run repair (T5), start waits (T6), proxy (T3).

## Open questions
None
