---
title: `devstack ollama ls` and `devstack ollama pull`
status: done
created-at: 2026-11-03
---

# Intent: `devstack ollama ls` and `devstack ollama pull`

Author: Ronaldo Gomes. Status: done

## Problem
Users can't list the project's Ollama models or add one without editing devstack.yaml and running `up` (spec: docs/specs/devstack-config-compose-host-ollama.md).

## Proposed outcome
- AC15: `devstack ollama ls` prints the project Ollama's models as a NAME / SIZE / MODIFIED table. With no models it prints `no models` and exits 0.
- AC16: `devstack ollama pull <model>...` downloads each named model into the project's Ollama with the same progress output as `up`. It never restarts any container and never edits devstack.yaml.
- AC17: `ollama ls` and `ollama pull` fail with a `devstack:` error suggesting `devstack up ollama` when the project's Ollama (container, or host with `host: true`) is not reachable. A model that doesn't exist fails `pull` with the model name and Ollama's message.

## Affected users and systems
Ollama users. internal/cli (new `ollama` command with `ls`/`pull` subcommands, usage), reuse of T2's model list/pull code, tests.

## Constraints
Target: project's ollama container when running in container mode, else host Ollama when devstack.yaml has `host: true`. `pull` names validated like `models` (not empty, not starting with `-`), duplicates pulled once, in order, stop at first failure, already-present prints `ready`. Ctrl-C stops the command; download continues in Ollama. Build the container target now from main; the host target (and reuse of T2's HTTP client in internal/stack/ollama.go) comes after PR #18 merges — merge origin/main then.

## Out of scope
`ollama rm`; editing devstack.yaml.

## Open questions
None
