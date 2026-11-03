---
title: up command
status: done
created-at: 2026-11-01
---

# Intent: up command

Author: Ronaldo Gomes. Status: done

## Problem
Starting the chosen services and knowing when they're ready is the core flow (spec: up).

## Proposed outcome
`devstack up [service...]`: Docker check, resolve services, port preflight, start via compose, per-service progress until healthy or timeout, print connection details. Re-running adds new services and leaves running ones alone. With no names and no config file it currently errors/defers to the checklist hook (T7 fills it in).
- AC2: `devstack up <service>...` starts exactly the named services and none others.
- AC3: `devstack up` with no names, in a folder with a config file, starts the services listed in that file.
- AC7: `up` shows per-service progress and only reports success once every started service passes its health check.
- AC8: If any service is not healthy within the timeout (default 120 seconds), `up` fails, names the unhealthy service(s), and suggests checking `devstack logs <service>` and Docker's memory allocation.
- AC9: If a required host port is already in use, `up` fails before starting any service, naming the port, the service that needs it, and how to override the port in the config file.
- AC10: On success, `up` prints connection details (URL/host:port, credentials, web UI address where applicable) for each started service.
- AC17 (up output): overridden values appear in `up` output.

## Affected users and systems
Developer; Docker containers for the project. up command + tests.

## Constraints
Uses T2 resolution and T3 stack. Ports owned by this project's already-running services are not conflicts. Expose a seam for 'no services chosen' so T7 can plug the checklist in. Depends on: T2, T3.
See tmp/team/handoff.md "Decisions already made".

## Out of scope
down/status/env/logs (T5, T6); interactive checklist UI (T7).

## Open questions
None
