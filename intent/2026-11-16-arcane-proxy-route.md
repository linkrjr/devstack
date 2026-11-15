---
title: Arcane route on the devstack proxy
status: todo
created-at: 2026-11-16
---

# Intent: Arcane route on the devstack proxy

Author: Ronaldo Gomes. Status: todo

## Problem
Arcane should be reachable by name through devstack's existing Traefik proxy, and that proxy must not go away while an Arcane cluster exists (spec: docs/specs/devstack-swarm-arcane.md).

## Proposed outcome
- AC1: After `devstack swarm create` with no flags, `http://arcane.swarm.localhost` (on the devstack proxy port) and `http://127.0.0.1:3552` both serve the Arcane sign-in page from the Mac, and signing in with username `arcane` and the password devstack printed succeeds without being asked to change it. (This task: `http://arcane.swarm.localhost` on the devstack proxy port.)
- AC7: With local Docker running, `swarm create` and `swarm start` start the devstack proxy if it isn't running and add the `arcane.swarm.localhost` route. Without local Docker, they still succeed, print a `devstack: warning:` naming `http://127.0.0.1:3552`, and the route is added by a later `swarm create` or `swarm start` once Docker runs. (This task: create; T6 calls the same step from start.)
- AC8: While a cluster with Arcane exists, `devstack down` in any project leaves the devstack proxy running and `http://arcane.swarm.localhost` working, even when no other project has routes.
- AC9: `swarm delete` removes the Arcane route, removes the devstack proxy if no project still needs it, and deletes the saved password; it still exits 0 without asking. (This task: the route and the proxy; the password is T1.)
- AC15: `devstack up`, `down`, `status`, `env`, `logs`, `list`, `config create`, `ollama` and `project compose` behave as before, apart from AC8 (the proxy stays up for Arcane), and never create, stop or read swarm VMs.

## Affected users and systems
devstack-proxy (Traefik on local Docker), `devstack up`/`down` proxy sync, `swarm create`/`delete`. internal/stack proxy code, internal/swarm or internal/cli swarm wiring, unit tests.

## Constraints
Decisions in tmp/team/handoff.md. The proxy finds routes from local container labels (docker provider constrained to the `devstack.service` label) and removes itself when no project has routes; the Arcane route must count as needing the proxy and must survive `devstack down`. Traefik in OrbStack reaches the Mac's 127.0.0.1:3552 via the host gateway (e.g. host.docker.internal). Respect the user's proxy port setting (~/.config/devstack/config.yaml) in the printed URL. Without local Docker: warn and carry on; swarm commands keep skipping the local daemon check. Expose one "ensure route" step T6 and T5 can call. Depends on: T1 (the recorded Arcane choice).

## Out of scope
Agents (T2), status (T4), re-run repair (T5, which calls this step), start (T6, which calls this step).

## Open questions
None
