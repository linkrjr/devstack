---
title: Add mysql catalog service (single node)
status: done
created-at: 2026-11-02
---

# Intent: Add mysql catalog service (single node)

Author: Ronaldo Gomes. Status: done

## Problem
Projects that use MySQL can't get it from devstack, so developers run it by hand (spec: docs/specs/more-services.md).

## Proposed outcome
A `mysql` catalog entry that works with list, up, status, env, logs, down and config overrides like postgres does.
- AC1: `devstack list` shows `mysql`, `mongodb` and `ollama` with their default version, host ports and description. (mysql part)
- AC2: `devstack up mysql` starts MySQL 8.4 on 127.0.0.1:3306; a client can log in with root / mysql and use the `devstack` database.
- AC16: `devstack env` prints `MYSQL_URL` for mysql ... Existing keys are unchanged. (MYSQL_URL part)
- AC18: All existing services, ports, credentials and env keys behave as before.

## Affected users and systems
Developers using devstack. internal/catalog (+ tests), README service table, integration test catalog coverage.

## Constraints
Version 8.4, port key `mysql` 3306, credentials user=root, password=mysql, database=devstack, data in a volume. env MYSQL_URL (not DATABASE_URL, so it coexists with postgres). Health check must only pass when the configured user can log in. Depends on: none.

## Out of scope
Replication (T7). Prompt in checklist (T8).

## Open questions
None
