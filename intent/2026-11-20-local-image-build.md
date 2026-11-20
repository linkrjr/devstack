---
title: Local image build support in up
status: done
created-at: 2026-11-20
---

# Intent: Local image build support in up

Author: Ronaldo Gomes. Status: done

Spec: docs/specs/superset.md

## Problem

Superset needs the MySQL driver, which the official image lacks. devstack only pulls images today; it needs a generic way for a catalog container to run a locally built image derived from an official one.

## Proposed outcome

A catalog container can declare that its image is built locally: a local image name/tag (e.g. `devstack/<service>:<version>`), the official base image it starts FROM (tagged by the service version), and the extra build steps. During `up`, after config/port checks and alongside the image-pull phase (before any container starts), each such image that is missing locally is built once; an existing one is reused, by every project. The build shows progress like an image pull, does not count toward `--timeout`, and a failed build (e.g. no network) fails `up` with a `devstack:` error naming the service and reason before any container starts. Unit tests cover: missing → built, present → not rebuilt, failure → error before start. No catalog service uses it yet (T3 does).
Covers the mechanism behind:
- AC19: The first `up` of a given superset version prepares a local Superset image that includes the MySQL driver; later `up`s with that version, including from other projects, reuse it and start without network access.

## Affected users and systems

Developers using devstack. internal/stack (up.go image pull phase, definition.go compose rendering), internal/catalog (Container type). No user-visible change on its own.

## Constraints

- Decisions in tmp/team/handoff.md ("Decisions already made") are binding.
- Go 1.26; unit tests with `go test ./...`; Docker tests with `go test -tags integration ./...`.
- Every existing service, port, credential, hostname and env key must behave as before (AC25).
- Must not change how pulled images work for any existing service.
- No new runtime dependencies beyond Docker/Compose already required.

## Out of scope

T2 adds the superset service; T3 switches superset to a locally built image using this mechanism.

## Open questions

None
