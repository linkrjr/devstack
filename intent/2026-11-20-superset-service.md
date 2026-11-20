---
title: Superset catalog service behind Traefik
status: done
created-at: 2026-11-20
---

# Intent: Superset catalog service behind Traefik

Author: Ronaldo Gomes. Status: done

Spec: docs/specs/superset.md

## Problem

Developers have no BI tool in devstack. Add `superset` as a catalog service served through the shared Traefik proxy, with SQLite or postgres metadata.

## Proposed outcome

`devstack up superset` runs Apache Superset 6.1.0 (official `apache/superset` image for now) at http://superset.<project>.localhost through the proxy, with no host port. A one-shot `superset-init` container runs migrations/`superset init` and creates the admin from `user`/`password` (default admin/admin) when missing, before the web app starts. Superset trusts proxy headers (proxy fix) and builds URLs from the public hostname and proxy port, so redirects/login/logout/share links stay on the proxy hostname and there is no login loop. Fixed SECRET_KEY. SQLite in `superset-data` by default; `database: postgres` uses a `superset` DB via `createDatabase("superset")`. No examples, no Celery/Redis. env, connection details (URL, user/password, metadata store), list, status, logs, config create and checklist all handle it. Unit tests plus an integration test that logs in through the proxy.
- AC1: `devstack list` shows a `superset` row with version 6.1.0, no host ports, proxy hostname `superset`, and a description.
- AC2: `devstack up superset` in a project folder starts Superset; `up` succeeds only when it is healthy, and `http://superset.<project>.localhost` shows the login page.
- AC3: Superset is served through the shared Traefik proxy at `http://superset.<project>.localhost`; no host port is published for it, and `up` starts the proxy when it is not running.
- AC4: With the proxy on another port (`~/.config/devstack/config.yaml` `proxy.port: 8080`), Superset answers at `http://superset.<project>.localhost:8080`, and its redirects and links (login redirect, logout, share and permalink URLs) use that hostname and port.
- AC5: Superset's redirects and links never point at the container's internal address or at `localhost:8088`, and logging in through the proxy keeps the session (no login loop).
- AC6: From a container on the stack network, `http://superset.<project>.localhost` (port 80) reaches Superset, the same as the other proxied services.
- AC7: A second project folder with the same name fails `up` naming the `superset` hostname and the other project, as for every other proxied service.
- AC8: Logging in with `admin` / `admin` succeeds on a fresh stack. With `credentials: {user: u, password: p}` under `superset` in `devstack.yaml`, on a fresh data volume, `u` / `p` succeeds and `admin` / `admin` fails.
- AC9: Without a `database` key, Superset's dashboards, charts and users survive `devstack down` and `devstack up`, and are gone after `devstack down --volumes` and `devstack up`.
- AC10: With `database: postgres` under `superset` and `up` run without names, the stack also runs `postgres` (added when not listed), a `superset` database exists on the postgres writer, and Superset's data survives `down` and `up`.
- AC11: `devstack up superset` (named on the command line) uses SQLite even when `devstack.yaml` sets `database: postgres`.
- AC12: `database` with a value other than `sqlite` or `postgres` under `superset` fails the command with a `devstack:` config error before anything starts.
- AC20: `devstack env` prints `SUPERSET_URL`, `SUPERSET_ADMIN` and `SUPERSET_ADMIN_PASSWORD` with the configured values.
- AC21: `devstack status` shows `superset` with its state and URL; the one-shot init container is not listed once it has succeeded.
- AC22: `devstack logs superset` shows the logs of the web app and of its one-shot init and database containers.
- AC23: `devstack config create` writes `superset:` with `database: postgres` when it was started that way, and with `version`/`credentials` only where they differ from the defaults.
- AC24: In the `up` checklist, checking `superset` shows a database choice row under it (SQLite or postgres), like nocodb.
- AC25: All existing services, ports, credentials, hostnames and `env` keys behave as before.

## Affected users and systems

Developers using devstack. internal/catalog/catalog.go (+tests), internal/config (any hard-coded lists of services accepting `database`, error text), internal/cli tests for list/env/status/config create/checklist, integration tests in internal/stack.

## Constraints

- Decisions in tmp/team/handoff.md ("Decisions already made") are binding.
- Go 1.26; unit tests with `go test ./...`; Docker tests with `go test -tags integration ./...`.
- Every existing service, port, credential, hostname and env key must behave as before (AC25).
- Model on nocodb/keycloak/openfga entries (Routes, Databases, OneShot init like openfgaMigrate).
- Superset config that cannot be set by env vars may be provided by the container entrypoint (e.g. writing a superset_config.py) — keep it inside the catalog entry.

## Out of scope

Local image with MySQL driver (T3); connection registration (T4); README (writer).

## Open questions

None
