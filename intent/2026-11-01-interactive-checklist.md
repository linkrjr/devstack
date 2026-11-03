---
title: Interactive service checklist for up
status: done
created-at: 2026-11-01
---

# Intent: Interactive service checklist for up

Author: Ronaldo Gomes. Status: done

## Problem
Without args or a config file, developers should pick services from a list instead of remembering names (spec: Choosing services).

## Proposed outcome
When `up` has no names and no config file, show a terminal checklist of the catalog with descriptions: arrows move, space toggles, enter confirms, Ctrl-C/Esc cancels without starting anything.
- AC4: `devstack up` with no names and no config file shows an interactive checklist of the catalog; confirming starts the checked services; confirming with nothing checked exits without starting anything and says so.

## Affected users and systems
Developer at an interactive terminal. Checklist UI + wiring into up's 'no services chosen' seam + tests of the selection logic.

## Constraints
A small TUI dependency is acceptable. If stdin is not a TTY, fail with a message telling the user to pass service names or add a config file. Depends on: T4.
See tmp/team/handoff.md "Decisions already made".

## Out of scope
Everything else in up (T4).

## Open questions
None
