---
title: Add ollama catalog service and models config key
status: done
created-at: 2026-11-02
---

# Intent: Add ollama catalog service and models config key

Author: Ronaldo Gomes. Status: done

## Problem
Developers building RAG, summarisation or judging pipelines need a local LLM server (spec: docs/specs/more-services.md).

## Proposed outcome
An `ollama` catalog entry (server only; model pulling is T5) and a `models` config key carried on the resolved service.
- AC1 (ollama part): `devstack list` shows `ollama` with its default version, host ports and description.
- AC15 (models part): `models` on any service other than ollama fails with a config error; an empty `models` list fails with a config error.
- AC16 (OLLAMA_HOST part): `devstack env` prints `OLLAMA_HOST` for ollama. Existing keys are unchanged.

## Affected users and systems
Developers using devstack. internal/catalog, internal/config (+ tests), README (service table, `models` key).

## Constraints
Pinned recent stable ollama/ollama tag (verify it exists), port key `api` 11434, no credentials, CPU only, models volume. `models`: list of non-empty names, default [llama3.2], duplicates collapsed. Connection details 'API' and 'Models'. Expose the resolved model list for T5. Depends on: none.

## Out of scope
Pulling models during up (T5). GPU. Model choice in checklist.

## Open questions
None
