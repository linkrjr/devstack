---
title: Arcane manager on create, password and --no-arcane
status: in-progress
created-at: 2026-11-16
---

# Intent: Arcane manager on create, password and --no-arcane

Author: Ronaldo Gomes. Status: in-progress

## Problem
`devstack swarm create` builds a Swarm with no UI. Every later Arcane task needs the base: the `--no-arcane` choice recorded with the cluster, a saved admin password, and the Arcane manager running on manager-1 (spec: docs/specs/devstack-swarm-arcane.md).

## Proposed outcome
On a new cluster, after every node is Ready, create (unless `--no-arcane`) generates and saves the admin password, starts the Arcane manager container on devstack-swarm-manager-1, waits within --timeout until it answers on 127.0.0.1:3552, records the Arcane choice with the node counts, and prints the direct URL and login. `swarm delete` deletes the saved password.
- AC1: After `devstack swarm create` with no flags, `http://arcane.swarm.localhost` (on the devstack proxy port) and `http://127.0.0.1:3552` both serve the Arcane sign-in page from the Mac, and signing in with username `arcane` and the password devstack printed succeeds without being asked to change it. (This task: the direct `http://127.0.0.1:3552` URL and sign-in; the proxy URL is T3.)
- AC4: `devstack swarm create --no-arcane` creates the cluster exactly as before this feature: no Arcane container or agent on any node, nothing on port 3552, no proxy route, and no saved password; every existing swarm acceptance criterion still holds.
- AC5: The admin password is random per cluster, meets Arcane's password policy, is saved in devstack's config directory readable only by the user, and is printed by `swarm create` and `swarm status`. (status printing of the password is T4; create prints it here.)
- AC9: `swarm delete` removes the Arcane route, removes the devstack proxy if no project still needs it, and deletes the saved password; it still exits 0 without asking. (This task: deleting the saved password only; the route and proxy are T3.)
- AC13: If Arcane setup fails during create (image pull fails, Arcane doesn't answer, an agent can't enroll), create exits 1 with a `devstack:` message naming the node and the step that failed and suggesting `devstack swarm create` to finish; the Swarm nodes are left `Ready` and usable. (This task: the manager steps — pull, start, not answering.)

## Affected users and systems
Developers running `devstack swarm create` / `delete`. internal/swarm (create, delete, recorded shape), internal/cli/swarm.go (`--no-arcane` flag, output), unit tests, a `swarm`-tagged VM test.

## Constraints
Decisions in tmp/team/handoff.md. Plain container, not a Swarm service; `ghcr.io/getarcaneapp/manager:latest`; restart policy; Docker socket; data volume; port 3552; `ARCANE_DEFAULT_ADMIN_USERNAME=arcane`, `ARCANE_DEFAULT_ADMIN_PASSWORD`, `ARCANE_ENCRYPTION_KEY`. Set a static admin API key too (`ARCANE_ADMIN_STATIC_API_KEY`) and save it next to the password, owner-only — T2 uses it to create enrollment tokens. Make sure sign-in doesn't force a password change. The recorded choice must be readable by clusters recorded before this feature (treat a missing field as "no Arcane"). Depends on: none.

## Out of scope
Agents (T2), the proxy route (T3), status lines/column (T4), re-run repair and choice mismatch (T5), start waiting (T6).

## Open questions
None
