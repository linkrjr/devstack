---
title: Arcane repair on create re-run
status: todo
created-at: 2026-11-16
---

# Intent: Arcane repair on create re-run

Author: Ronaldo Gomes. Status: todo

## Problem
A re-run of `swarm create` already repairs missing nodes; it must also repair Arcane and refuse a different Arcane choice (spec: docs/specs/devstack-swarm-arcane.md).

## Proposed outcome
- AC10: Re-running `swarm create` on a cluster created with Arcane sets up whatever Arcane part is missing (the manager container, any agent, the proxy route) and ends with AC1–AC3 true. A node VM recreated by a re-run gets its agent and it connects.
- AC11: If `devstack-swarm-manager-1` is recreated by a re-run, Arcane is set up again with the same saved password, and every agent re-enrolls and shows connected.
- AC12: Re-running `swarm create` with `--no-arcane` on a cluster built with Arcane, or without it on a cluster built with `--no-arcane`, fails with exit 1, names the existing and requested choice, suggests `devstack swarm delete`, and changes no VM.

## Affected users and systems
`devstack swarm create` on an existing cluster. internal/swarm re-run code, unit tests, `swarm`-tagged VM test.

## Constraints
Decisions in tmp/team/handoff.md. Order: counts differ → fail; any VM stopped → fail; Arcane choice differs → fail naming existing and requested, suggest delete, no VM changed; else repair nodes as today, then Arcane manager (same saved password and API key if manager-1 is recreated), agents (all re-enroll if manager-1 was recreated), and the proxy route (T3's ensure step). A healthy cluster with all Arcane parts prints status and exits 0. Depends on: T2, T3.

## Out of scope
start (T6), status column (T4).

## Open questions
None
