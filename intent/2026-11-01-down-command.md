---
title: down command with --volumes
status: done
created-at: 2026-11-01
---

# Intent: down command with --volumes

Author: Ronaldo Gomes. Status: done

## Problem
Developers need to stop a stack, keeping data by default or wiping it on purpose (spec: Business rules).

## Proposed outcome
`devstack down` stops and removes the current project's containers keeping volumes; `--volumes` also removes the project's volumes. Nothing running → succeeds with a message.
- AC14: `devstack down` stops and removes the project's services but keeps their data; a later `up` sees the same data.
- AC15: `devstack down --volumes` also deletes the project's service data; a later `up` starts fresh.

## Affected users and systems
Developer; this project's containers/volumes only. down command + tests.

## Constraints
Uses T3 stack wrapper and Docker check. Must never touch other projects' containers/volumes. Depends on: T3.
See tmp/team/handoff.md "Decisions already made".

## Out of scope
up/status/env/logs.

## Open questions
None
