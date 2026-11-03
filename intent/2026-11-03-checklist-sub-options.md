---
title: Checklist sub-options (replication, host Ollama)
status: done
created-at: 2026-11-03
---

# Intent: Checklist sub-options (replication, host Ollama)

Author: Ronaldo Gomes. Status: done

## Problem
The checklist asks y/N follow-up questions after confirm, which is error-prone. Options should sit right under the service they belong to (spec: docs/specs/devstack-config-compose-host-ollama.md).

## Proposed outcome
- AC6: In the checklist, checking `postgres` or `mysql` shows an indented `[ ] setup read-write replication` row right under it. Checking `ollama` shows `[ ] use Ollama running on the host`.
- AC7: A sub-option row is a cursor stop, and space toggles it. Unchecking the parent hides the row and clears its tick. Re-checking the parent shows the row unticked.
- AC8: After confirming the checklist, no `Run <service> with a read replica? [y/N]` question is asked. Ticked sub-options apply directly.

## Affected users and systems
Interactive `up` users. internal/cli checklist/up (+ tests); remove askReplicas.

## Constraints
Drive replication sub-options from catalog Service.Replica, not a hard-coded list. Host Ollama sub-option sets the same field T2 adds (Resolved.Host). Unchecking a parent while its sub-row is highlighted moves the cursor to the parent. Rows never wrap; redraw handles changing row count. Enter confirms, Esc/Ctrl-C cancels as today. Names on the command line still single-node, container mode, no questions. Build the replication sub-option now; the host Ollama sub-option sets T2's Resolved.Host — add it after PR #18 merges (merge origin/main).

## Out of scope
Model selection in the checklist.

## Open questions
None
