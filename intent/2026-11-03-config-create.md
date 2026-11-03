---
title: `devstack config create`
status: done
created-at: 2026-11-03
---

# Intent: `devstack config create`

Author: Ronaldo Gomes. Status: done

## Problem
A stack started from names or the checklist can't be saved, so it must be rebuilt by hand (spec: docs/specs/devstack-config-compose-host-ollama.md).

## Proposed outcome
- AC1: `devstack config create` writes devstack.yaml with every service that has a container (running, starting or unhealthy). Stopped services are left out.
- AC2: The generated file lists version, ports and credentials only where they differ from the catalog defaults. It sets `replica: true` for a service that runs a reader, lists ollama's `models` as the models currently in the project's Ollama, and sets `host: true` for ollama when the existing devstack.yaml already sets it and the host Ollama is reachable.
- AC3: `devstack down` followed by `devstack up` with the generated file starts the same services with the same settings.
- AC4: If devstack.yaml exists, `config create` fails with a `devstack:` error that names the file, and the file is unchanged. With `--force`, the file is overwritten.
- AC5: With no service that has a container, `config create` fails with a `devstack:` error and writes no file.

## Affected users and systems
All devstack users. internal/cli (new `config` command with `create` subcommand), reading effective settings from running containers (labels/inspect) in internal/stack, YAML writing, tests.

## Constraints
Writes only `./devstack.yaml`, never searches parent folders, overwrites only with `--force`. Output must pass the same validation `up` applies; default-only services written as `name:`. Success prints the path and services included. Settings come from the running containers (record them at `up` time, e.g. as container labels, if they can't be read back otherwise). Build everything else now; the `host: true` capture uses T2 (PR #18) once merged — merge origin/main then.

## Out of scope
Project compose (T6).

## Open questions
None
