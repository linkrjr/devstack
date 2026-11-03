---
title: Checklist asks about read replicas
status: done
created-at: 2026-11-02
---

# Intent: Checklist asks about read replicas

Author: Ronaldo Gomes. Status: done

## Problem
Users picking services interactively should be able to turn on replication without writing devstack.yaml (spec: docs/specs/more-services.md).

## Proposed outcome
After confirming the checklist, a y/N question per checked replication-capable service.
- AC13: In the interactive checklist, confirming with `postgres` and/or `mysql` checked asks, for each, "Run <service> with a read replica? [y/N]"; Enter means No.
- AC14 (command-line part): Services named on the command line ... run as a single node, with no prompt.

## Affected users and systems
Users of the interactive checklist. internal/cli checklist/up (+ tests), README checklist section.

## Constraints
Drive the prompt from T6's 'supports replication' flag, not a hard-coded list (mysql gets it once T7 merges). Esc/Ctrl-C at the question cancels up and starts nothing. Raw-terminal output conventions as in the checklist. Depends on: T6.

## Out of scope
Model selection in the checklist.

## Open questions
None
