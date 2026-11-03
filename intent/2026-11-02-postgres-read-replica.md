---
title: Postgres read replica via replica: true
status: done
created-at: 2026-11-02
---

# Intent: Postgres read replica via replica: true

Author: Ronaldo Gomes. Status: done

## Problem
Apps that split reads and writes can't test that locally (spec: docs/specs/more-services.md).

## Proposed outcome
`replica: true` under postgres runs a writer and a streaming read-only reader; this task also defines the generic replication seam T7 and T8 reuse.
- AC9: `replica: true` under `postgres` starts a writer on 5432 and a read-only reader on 5433; a row written to the writer can be read from the reader within a few seconds; writes to the reader are rejected.
- AC11 (postgres part): The reader's host port can be overridden with the `reader` port key; port preflight checks it like any other port.
- AC12 (postgres part): With replication on, `up` and `status` show a Writer URL and a Reader URL; `up` succeeds only when both are healthy.
- AC14 (config part): services from devstack.yaml without `replica: true` run as a single node.
- AC15 (replica part): `replica` on any service other than postgres or mysql fails with a config error.
- AC16 (postgres part): `devstack env` prints `DATABASE_READER_URL` for postgres with replication. Existing keys are unchanged.

## Affected users and systems
Developers using postgres. internal/catalog, internal/config, internal/stack (definition, up health, port preflight), internal/cli (status/env/logs, list reader port), README.

## Constraints
One reader only, reader port key `reader` default 5433, same credentials. Health waits for reader connected and replicating; failures name writer or reader. status shows the worse state. logs shows both containers. list shows the reader port noted as replication-only. Single-node output, container names and volumes unchanged when replica is off (existing data must keep working). Seam: services declare replication support so mysql (T7) and the checklist (T8) reuse it. Depends on: none.

## Out of scope
MySQL replica (T7), checklist prompt (T8), failover, >1 reader.

## Open questions
None
