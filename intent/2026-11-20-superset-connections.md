---
title: Auto-register postgres/mysql connections in Superset after up
status: todo
created-at: 2026-11-20
---

# Intent: Auto-register postgres/mysql connections in Superset after up

Author: Ronaldo Gomes. Status: todo

Spec: docs/specs/superset.md

## Problem

Developers want Superset already connected to the project's SQL databases.

## Proposed outcome

After superset is healthy (and after Ollama model pulls), each `up` that ends with superset running adds the Superset database connections `postgres`, `postgres (reader)`, `mysql`, `mysql (reader)` for services in the stack (readers only with replica), via Superset's REST API logged in as the admin. They use the services' configured database and credentials and stack-network host names, not host ports. Existing connections by those names are left untouched; nothing is ever edited or deleted. One output line per connection added, none otherwise. Failure: `up` exits 1 with a `devstack:` error naming the connection and reason; containers keep running; a later `up` retries. Not registered: superset metadata DB, non-SQL services. Unit tests with a fake Superset API; integration test running `select 1` on each.
- AC13: After `up` with `postgres` and `superset` in the stack, Superset lists a database connection named `postgres` that reaches the project's postgres database with the configured credentials, and a SQL Lab query `select 1` on it returns 1.
- AC14: After `up` with `mysql` and `superset` in the stack, Superset lists a connection named `mysql` that reaches the `devstack` database, and `select 1` on it returns 1.
- AC15: With `replica: true` on postgres or mysql, Superset also lists `postgres (reader)` or `mysql (reader)`, connected to the reader.
- AC16: Starting `superset` first and running `devstack up postgres` later adds the `postgres` connection during that later `up`.
- AC17: A connection the user has edited or one they added under any name is unchanged after another `up`; connections are never deleted by devstack, including when postgres or mysql is no longer in the stack.
- AC18: If a connection cannot be added, `up` exits with status 1 and a `devstack:` error naming the connection and the reason; the superset, postgres and mysql containers keep running.

## Affected users and systems

Developers using devstack. internal/stack (new post-health step, like ollama_models.go), internal/cli/up.go wiring; tests.

## Constraints

- Decisions in tmp/team/handoff.md ("Decisions already made") are binding.
- Go 1.26; unit tests with `go test ./...`; Docker tests with `go test -tags integration ./...`.
- Every existing service, port, credential, hostname and env key must behave as before (AC25).
- Depends on T3 merged (MySQL driver).
- Superset is reached from the host through the proxy hostname for API calls (or another approach that works with any proxy port).

## Out of scope

README (writer).

## Open questions

None
