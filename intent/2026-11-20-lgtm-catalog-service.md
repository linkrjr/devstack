---
title: lgtm catalog service with unit tests
status: in-progress
created-at: 2026-11-20
---

# Intent: lgtm catalog service with unit tests

Author: Ronaldo Gomes. Status: in-progress

## Problem

devstack has no place for an app's OpenTelemetry logs, traces and metrics. Developers run Grafana, Loki, Tempo and Mimir by hand or ship nothing locally (docs/specs/grafana-lgtm.md).

## Proposed outcome

A new `lgtm` catalog service running `grafana/otel-lgtm` (default 0.41.0) as one container, with Grafana behind the shared Traefik proxy at `grafana.<project>.localhost` and OTLP on 127.0.0.1 host ports, covered by unit tests. Covers:

- AC1: `devstack list` shows an `lgtm` row with version 0.41.0, host ports `otlp_grpc: 4317` and `otlp_http: 4318`, proxy hostname `grafana`, and a description.
- AC2: `devstack up lgtm` succeeds only when it is healthy and ready to receive OTLP, and prints connection details.
- AC3: Through the Traefik proxy, `http://grafana.<project>.localhost` shows the Grafana login page; no host port is published for Grafana.
- AC4: With the proxy on another port (`~/.config/devstack/config.yaml` `proxy.port: 8080`), Grafana answers at `http://grafana.<project>.localhost:8080`, and Grafana's own redirects and links (login redirect, share links) use that hostname and port.
- AC6: Grafana's redirects and links never point at the container's internal address or at `localhost:3000`.
- AC7: Logging in with `admin` / `admin` succeeds on a fresh stack; with `credentials: {user: u, password: p}` under `lgtm` on a fresh data volume, `u` / `p` succeeds and `admin` / `admin` fails. Visiting Grafana without logging in shows the login page (no anonymous access).
- AC8: Grafana lists Loki, Tempo and Mimir (Prometheus-compatible) data sources that work without any setup.
- AC11: `ports: {otlp_grpc: N, otlp_http: M}` under `lgtm` moves the host ports; a port that is already in use or wanted by another service fails `up` before anything starts, naming the port, the service and the key.
- AC13: `devstack env` prints `GRAFANA_URL`, `GRAFANA_ADMIN`, `GRAFANA_ADMIN_PASSWORD`, `OTEL_EXPORTER_OTLP_ENDPOINT` (`http://localhost:<otlp_http>`) and `OTEL_EXPORTER_OTLP_PROTOCOL` (`http/protobuf`).
- AC14: `devstack status`, `devstack logs lgtm`, `devstack config create` and the `up` checklist handle `lgtm` like any other service.
- AC15: Keys under `lgtm` other than `version`, `ports` and `credentials` fail as config errors before anything starts.
- AC16: The logs, metrics and state of other stack services are not sent to `lgtm`.
- AC17: All existing services, ports, credentials, hostnames and `env` keys behave as before.

## Affected users and systems

Developers using devstack. Mainly internal/catalog/catalog.go (+ catalog_test.go); generic code in internal/config, internal/stack, internal/cli only if the entry needs it.

## Constraints

See "Decisions already made" in tmp/team/handoff.md: one container `lgtm`, volume `lgtm-data`, Route Sub `grafana` on container port 3000, Grafana root URL = proxy URL (incl. non-80 port), anonymous access off, admin from credentials, OTLP ports `otlp_grpc` 4317 / `otlp_http` 4318, healthcheck covering Grafana and both OTLP receivers, env keys as listed. Depends on nothing.

## Out of scope

Docker-backed integration tests (T2: intent/2026-11-20-lgtm-integration-tests.md). README (writer, at the end).

## Open questions

None
