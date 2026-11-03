---
title: Host Ollama mode (`ollama: host: true`)
status: done
created-at: 2026-11-03
---

# Intent: Host Ollama mode (`ollama: host: true`)

Author: Ronaldo Gomes. Status: done

## Problem
Developers already running Ollama on their Mac must also run one in Docker. devstack should use the host Ollama instead, and containers must be able to reach it (spec: docs/specs/devstack-config-compose-host-ollama.md).

## Proposed outcome
- AC9: `ollama: host: true` in devstack.yaml makes `up` start no ollama container. `host` on any service other than ollama fails with a config error.
- AC10: With host Ollama, `up` fails with a `devstack:` error and a hint to start Ollama on the host if the host API does not answer on the `api` port (default 11434).
- AC11: With host Ollama, `up` fails with a `devstack:` error and a hint (set `OLLAMA_HOST=0.0.0.0` for the host Ollama and restart it) if a container cannot reach `http://host.docker.internal:<api port>`.
- AC12: With host Ollama, `up` pulls the missing `models` into the host Ollama with the same output and failure rules as the container mode.
- AC14: With host Ollama, `status` shows ollama as host-backed, with the state `running` when reachable and `unreachable` otherwise. `env` prints `OLLAMA_HOST=http://localhost:<api port>`. `down` and `down --volumes` never touch the host Ollama.

## Affected users and systems
Ollama users. internal/config (new `host` key, Resolved.Host), internal/stack (up flow, model pulls via HTTP API or host, reachability checks), internal/cli (status/env/up output), catalog ollama entry, tests.

## Constraints
`host` is boolean, ollama only, default false; same null/unset handling as `replica`. `ports: api:` is the host Ollama port; not published, not port-checked as "in use" in host mode. Order in up: usual checks → host API check → in-container check (short-lived container with `--add-host host.docker.internal:host-gateway`) → model pulls. Host checks count toward `--timeout`; pulls don't. up/status print host URL `http://localhost:<port>`, container URL `http://host.docker.internal:<port>` and model list. devstack never starts/stops host Ollama. Expose a `Resolved.Host`-style field so T4 (checklist) can set it like Replica. Make model listing/pulling reusable by T3 (ollama ls/pull) for both container and host targets. Depends on: none.

## Out of scope
Checklist sub-option (T4), `ollama ls/pull` commands (T3), host-gateway on stack containers (T1).

## Open questions
None
