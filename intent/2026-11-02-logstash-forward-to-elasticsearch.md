---
title: Logstash forwards events to Elasticsearch and stdout
status: done
created-at: 2026-11-02
---

# Intent: Logstash forwards events to Elasticsearch and stdout

Author: Ronaldo Gomes. Status: done

## Problem
In elk, Logstash only prints events and never sends them to Elasticsearch, so Kibana shows nothing shipped through Logstash (spec: docs/specs/more-services.md).

## Proposed outcome
Logstash's pipeline: beats input on 5044, outputs to Elasticsearch (elastic user, configured password, default index/data stream) and stdout.
- AC17: An event sent to Logstash's beats input appears in Elasticsearch (searchable in Kibana) and in `devstack logs elk`.
- AC18: All existing services, ports, credentials and env keys behave as before, apart from AC17.

## Affected users and systems
Developers using elk. internal/catalog elk entry (logstash container), possibly internal/stack if a config mechanism is needed; README elk notes (remove the 'does not forward' note; note running stacks need down/up).

## Constraints
The catalog has no mounted-file mechanism; prefer env/entrypoint (e.g. Logstash's config string setting) over adding one. Password override must keep working (incl. special chars). Logstash should wait for Elasticsearch. Depends on: none.

## Out of scope
Custom pipelines, index naming config.

## Open questions
None
