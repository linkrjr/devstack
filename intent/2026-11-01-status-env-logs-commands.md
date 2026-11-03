---
title: status, env and logs commands
status: done
created-at: 2026-11-01
---

# Intent: status, env and logs commands

Author: Ronaldo Gomes. Status: done

## Problem
Developers need to see what's running, get connection details into their app, and read logs (spec: Detailed behaviour).

## Proposed outcome
`devstack status`, `devstack env`, `devstack logs [service]` for the current project only.
- AC11: `devstack status` lists the current project's services with state (running, starting, unhealthy, stopped) and their connection details; with nothing running it says so.
- AC12: `devstack env` prints `KEY=VALUE` lines for each running service's connection details, suitable for appending to a `.env` file; with nothing running it prints nothing and exits successfully.
- AC13: `devstack logs <service>` streams that service's logs; `devstack logs` with no name streams all of the project's services.
- AC17 (status/env output): overridden values appear in `status` and `env` output.

## Affected users and systems
Developer. status/env/logs commands + tests.

## Constraints
Uses T2 effective settings (for overrides) and T3 stack wrapper. Unknown service name for logs → AC6-style error. Depends on: T2, T3.
See tmp/team/handoff.md "Decisions already made".

## Out of scope
up/down; checklist.

## Open questions
None
