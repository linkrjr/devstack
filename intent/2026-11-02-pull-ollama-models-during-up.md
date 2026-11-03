---
title: Pull ollama models during up
status: done
created-at: 2026-11-02
---

# Intent: Pull ollama models during up

Author: Ronaldo Gomes. Status: done

## Problem
Ollama is only useful with models present; up should fetch the configured ones (spec: docs/specs/more-services.md).

## Proposed outcome
After the ollama server is healthy, up pulls each missing model in list order with progress, outside --timeout.
- AC4: `devstack up ollama` with no config starts Ollama on 127.0.0.1:11434 and pulls `llama3.2`; `up` reports success only after the model is available.
- AC5: With `ollama: models: [a, b, c]` in devstack.yaml, `up` pulls each missing model, shows progress per model, and after success all listed models answer API requests.
- AC6: Model download time does not count toward `--timeout`.
- AC7: A model name that doesn't exist fails `up` with a `devstack:` error naming the model; the Ollama container stays running.
- AC8: Models already downloaded are not downloaded again on a later `up`, and survive `down` (deleted only by `down --volumes`).

## Affected users and systems
Developers using ollama. internal/stack up flow and/or internal/cli up, tests; README up section.

## Constraints
Progress: one line per model with name and progress on a terminal; one start + one finish line otherwise. Present models print 'ready'. Ctrl-C during pull behaves like Ctrl-C during up. Unit tests must not download real models; one integration test may use a tiny model. Depends on: T4.

## Out of scope
Deleting models removed from the list. GPU.

## Open questions
None
