---
title: Add mongodb catalog service
status: done
created-at: 2026-11-02
---

# Intent: Add mongodb catalog service

Author: Ronaldo Gomes. Status: done

## Problem
Projects that use MongoDB can't get it from devstack (spec: docs/specs/more-services.md).

## Proposed outcome
A `mongodb` catalog entry working with all commands and overrides.
- AC1 (mongodb part): `devstack list` shows `mongodb` with its default version, host ports and description.
- AC3: `devstack up mongodb` starts MongoDB 8 on 127.0.0.1:27017; a client can authenticate with root / mongo.
- AC16 (MONGODB_URL part): `devstack env` prints `MONGODB_URL` for mongodb. Existing keys are unchanged.
- AC18: All existing services, ports, credentials and env keys behave as before.

## Affected users and systems
Developers using devstack. internal/catalog (+ tests), README.

## Constraints
Version 8, port key `mongodb` 27017, credentials user=root, password=mongo, single node (no replica set), data in a volume, env MONGODB_URL (URL-escaped credentials, authSource as needed so the URL works as printed). Depends on: none.

## Out of scope
Replica sets, sharding.

## Open questions
None
