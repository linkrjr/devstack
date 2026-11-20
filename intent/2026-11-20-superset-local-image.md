---
title: Build superset from a local image with the MySQL driver
status: done
created-at: 2026-11-20
---

# Intent: Build superset from a local image with the MySQL driver

Author: Ronaldo Gomes. Status: done

Spec: docs/specs/superset.md

## Problem

Superset must reach the project's MySQL, but the official image ships without the MySQL driver.

## Proposed outcome

Superset's web and init containers run `devstack/superset:<version>`, built with T1's mechanism FROM `apache/superset:<version>` plus the MySQL client driver and the postgres driver (psycopg2-binary; the official 6.1.0 image has neither, and T2's `database: postgres` metadata store needs it). A changed `version` builds its own image. After this, a SQLAlchemy `mysql://` URL works from inside the superset container.
- AC19: The first `up` of a given superset version prepares a local Superset image that includes the MySQL driver; later `up`s with that version, including from other projects, reuse it and start without network access.

## Affected users and systems

Developers using devstack. internal/catalog superset entry (+tests); integration test that the driver imports in the built image.

## Constraints

- Decisions in tmp/team/handoff.md ("Decisions already made") are binding.
- Go 1.26; unit tests with `go test ./...`; Docker tests with `go test -tags integration ./...`.
- Every existing service, port, credential, hostname and env key must behave as before (AC25).
- Depends on T1 (build mechanism) and T2 (superset entry), both merged.

## Out of scope

Registering connections (T4).

## Open questions

None
