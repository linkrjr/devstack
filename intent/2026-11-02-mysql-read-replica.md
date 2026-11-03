---
title: MySQL read replica via replica: true
status: done
created-at: 2026-11-02
---

# Intent: MySQL read replica via replica: true

Author: Ronaldo Gomes. Status: done

## Problem
Same read/write split need for MySQL users (spec: docs/specs/more-services.md).

## Proposed outcome
`replica: true` under mysql uses T6's seam to run a writer plus a read-only reader.
- AC10: `replica: true` under `mysql` does the same with writer on 3306 and reader on 3307.
- AC11 (mysql part): The reader's host port can be overridden with the `reader` port key; port preflight checks it like any other port.
- AC12 (mysql part): With replication on, `up` and `status` show a Writer URL and a Reader URL; `up` succeeds only when both are healthy.
- AC16 (mysql part): `devstack env` prints `MYSQL_READER_URL` with replication.

## Affected users and systems
Developers using mysql. internal/catalog mysql entry, tests, README.

## Constraints
Reuse T6's replication seam, don't add a second mechanism. Reader rejects writes (read_only/super_read_only). Depends on: T1, T6.

## Out of scope
Postgres replica, checklist prompt.

## Open questions
None
