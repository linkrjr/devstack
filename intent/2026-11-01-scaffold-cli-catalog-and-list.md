---
title: Scaffold CLI, service catalog and list
status: done
created-at: 2026-11-01
---

# Intent: Scaffold CLI, service catalog and list

Author: Ronaldo Gomes. Status: done

## Problem
Every other command needs the devstack binary and a single source of truth for the built-in services (spec: Catalog).

## Proposed outcome
A Go module at the repo root building a `devstack` binary (`go install .`) with subcommand dispatch and usage/help, plus the built-in catalog of 9 services (floci-aws, postgres, redis, rabbitmq, mailpit, elk, vault, kafka, forgejo), each with description, image + default version, default host port(s), default credentials, a health check and connection-detail / env-var templates.
- AC1: `devstack list` prints every catalog service with its name, a one-line description, default version and default host port(s).

## Affected users and systems
Developer running devstack. New: go.mod, main package, catalog package, list command, tests.

## Constraints
Go stdlib for flag/dispatch. `list` must NOT require Docker (AC18 exemption). Catalog types are the seam later tasks consume: keep them plain data. Depends on: none.
See tmp/team/handoff.md "Decisions already made".

## Out of scope
Config file (T2), Docker interaction (T3), up/down/status/env/logs (T4-T6), checklist (T7).

## Open questions
None
