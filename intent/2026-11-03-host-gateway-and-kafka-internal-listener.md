---
title: Host-gateway mapping on all containers and Kafka in-network listener
status: done
created-at: 2026-11-03
---

# Intent: Host-gateway mapping on all containers and Kafka in-network listener

Author: Ronaldo Gomes. Status: done

## Problem
Containers must reach a host Ollama via `host.docker.internal` on Docker Desktop, OrbStack and Colima, and a project container on the stack network must be able to use Kafka, which today only advertises `localhost:9092` (spec: docs/specs/devstack-config-compose-host-ollama.md).

## Proposed outcome
Every container devstack starts carries `host.docker.internal:host-gateway`; Kafka gets a second listener for clients on the stack network (e.g. `kafka:19092`) while `localhost:9092` from the host keeps working.
- AC13: Every devstack container can resolve `host.docker.internal` to the host, on Docker Desktop, OrbStack and Colima.
- AC20 (Kafka part): An `app` container started from that output can connect to every running service, including Kafka.
- AC22 (Kafka part): Kafka is still reachable from the host at `localhost:9092`.

## Affected users and systems
All devstack users. Compose definition generation (internal/stack), kafka catalog entry (internal/catalog), their tests, integration test for kafka from a container on the network.

## Constraints
Expose the in-network Kafka address in a way T6 (project compose) can read from the catalog (e.g. an internal port/listener detail), not hard-coded in T6. Existing ports, env keys and health checks unchanged. Depends on: none.

## Out of scope
Host Ollama mode (T2), project compose output (T6).

## Open questions
None
