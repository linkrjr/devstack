---
title: Keycloak, OpenFGA and NocoDB services with a database choice
status: done
created-at: 2026-11-18
---

# Intent: Keycloak, OpenFGA and NocoDB services with a database choice

Author: Ronaldo Gomes. Status: done

## Problem
Projects that need identity (Keycloak), authorization (OpenFGA) or a quick data UI (NocoDB) run them by hand. Each can keep its data in its own store or in PostgreSQL, and developers want the PostgreSQL option without wiring it themselves.

## Proposed outcome
- `keycloak` (26.8, dev mode), `openfga` (v1.22) and `nocodb` (2026.10.1) are catalog services behind the proxy.
- Each offers two databases: its own store (keycloak H2, openfga and nocodb SQLite; the default) or `postgres`. `database: postgres` in devstack.yaml, or the checklist's radio sub-option, picks it.
- Picking postgres in the checklist checks the `postgres` row, unless it is already checked or already running in the project. No replication unless postgres is already set up for it (ticked in the checklist, `replica: true` in the file, or a running reader).
- With postgres, the service gets its own database on the writer, created by a one-shot container; OpenFGA runs its migrations in a one-shot container for SQLite and postgres alike.

## Affected users and systems
`up` (config file and checklist), `status`, `logs`, `config create`. internal/catalog, internal/config, internal/stack (one-shot containers, depends_on conditions), internal/cli checklist/up/inspect, README.

## Constraints
Command-line names keep the default store, like `replica`. A postgres added only as a database is left as it runs (recorded settings, reader).

## Out of scope
MySQL as a database option; moving data between stores.

## Open questions
None
