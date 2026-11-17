---
title: swarm start waits for Arcane
status: todo
created-at: 2026-11-16
---

# Intent: swarm start waits for Arcane

Author: Ronaldo Gomes. Status: todo

## Problem
After `swarm stop` / `swarm start`, Arcane and its agents restart on their own, but start must confirm they're up and restore the proxy route (spec: docs/specs/devstack-swarm-arcane.md).

## Proposed outcome
- AC14: After `swarm stop` then `swarm start`, Arcane and every agent come back on their own; `swarm start` waits within `--timeout` until Arcane answers and every agent is connected, else exits 1 naming what isn't up and suggesting `devstack swarm status`. Arcane's data (users, settings) survives the stop and start.
- AC7: With local Docker running, `swarm create` and `swarm start` start the devstack proxy if it isn't running and add the `arcane.swarm.localhost` route. Without local Docker, they still succeed, print a `devstack: warning:` naming `http://127.0.0.1:3552`, and the route is added by a later `swarm create` or `swarm start` once Docker runs. (This task: start.)

## Affected users and systems
`devstack swarm start`. internal/swarm start code, unit tests, `swarm`-tagged VM test.

## Constraints
Decisions in tmp/team/handoff.md. After nodes are Ready, wait within the same --timeout for Arcane to answer and every agent to connect; on timeout exit 1 naming what isn't up and suggesting `devstack swarm status`. Then call T3's ensure-route step. Nothing changes for `--no-arcane` clusters. `stop` is unchanged. Depends on: T2, T3.

## Out of scope
create re-run (T5), status (T4).

## Open questions
None
