---
title: Docker runtime check and per-project compose stack
status: done
created-at: 2026-11-01
---

# Intent: Docker runtime check and per-project compose stack

Author: Ronaldo Gomes. Status: done

## Problem
All runtime commands need Docker and must only act on the current folder's stack (spec: Project isolation, errors).

## Proposed outcome
A Docker availability check used by every command except `list`, distinguishing 'not installed' from 'not running'; per-project stack naming derived from the current folder (sanitised for compose project names); generation of the Docker Compose definition for a set of resolved services (images, ports, credentials env, named volumes, health checks), and a thin wrapper to run `docker compose` for that project.
- AC18: If Docker is not installed or not running, every command (except `list`) exits immediately with a message saying which, and how to fix it (e.g. start Docker Desktop/OrbStack/Colima).
- AC16 (foundation): Two project folders run independent stacks: data, containers and status of one are never shown or affected by commands run in the other.

## Affected users and systems
Docker on the developer's Mac. New docker/stack package + tests (unit tests must not need a running Docker).

## Constraints
Any Docker-compatible runtime: shell out to `docker` / `docker compose`. Compose file goes somewhere that doesn't clutter the project (e.g. user cache dir keyed by project) or is piped via stdin. Consumes T1 catalog types and effective settings shape from T2 (agree via T1 types). Depends on: T1.
See tmp/team/handoff.md "Decisions already made".

## Out of scope
up/down/status/logs/env command behaviour (T4-T6).

## Open questions
None
