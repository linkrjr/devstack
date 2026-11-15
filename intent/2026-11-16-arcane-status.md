---
title: Arcane in swarm status
status: todo
created-at: 2026-11-16
---

# Intent: Arcane in swarm status

Author: Ronaldo Gomes. Status: todo

## Problem
Users need to find Arcane's URLs and login and see whether each node's Arcane part is up (spec: docs/specs/devstack-swarm-arcane.md).

## Proposed outcome
- AC6: `swarm status` shows the Arcane URLs (proxy and direct), the username and the password, and an Arcane column per node with one of `manager`, `manager down`, `agent connected`, `agent down` or `none`. On a `--no-arcane` cluster it shows no Arcane lines and no Arcane column.
- AC5: The admin password is random per cluster, meets Arcane's password policy, is saved in devstack's config directory readable only by the user, and is printed by `swarm create` and `swarm status`. (This task: `swarm status` prints the password.)

## Affected users and systems
`devstack swarm status` output (and create's final status print). internal/swarm status, unit tests.

## Constraints
Decisions in tmp/team/handoff.md. Manager-1 row: `manager` when Arcane answers, `manager down` when not; other rows: `agent connected`, `agent down` (set up but not connected), `none` (not set up, e.g. VM missing). Show the proxy URL (T3's hostname with the proxy port) and the direct URL. Status must still work with no cluster and on a `--no-arcane` cluster (no Arcane lines or column). Depends on: T2.

## Out of scope
Changing create/start/delete behaviour.

## Open questions
None
