---
title: lgtm integration tests
status: in-progress
created-at: 2026-11-20
---

# Intent: lgtm integration tests

Author: Ronaldo Gomes. Status: in-progress

## Problem

The `lgtm` service's real behaviour (OTLP ingest into Loki/Tempo/Mimir, proxy hostname and port in Grafana's links, login, persistence) only shows up against Docker, so it needs integration tests like superset's (docs/specs/grafana-lgtm.md).

## Proposed outcome

`go test -tags integration` tests for `lgtm` covering:

- AC2: `devstack up lgtm` succeeds only when it is healthy and ready to receive OTLP, and prints connection details.
- AC3: Through the Traefik proxy, `http://grafana.<project>.localhost` shows the Grafana login page; no host port is published for Grafana.
- AC4: With the proxy on another port (`~/.config/devstack/config.yaml` `proxy.port: 8080`), Grafana answers at `http://grafana.<project>.localhost:8080`, and Grafana's own redirects and links (login redirect, share links) use that hostname and port.
- AC5: From a container on the stack network, `http://grafana.<project>.localhost` (port 80) reaches Grafana, the same as the other proxied services.
- AC6: Grafana's redirects and links never point at the container's internal address or at `localhost:3000`.
- AC7: Logging in with `admin` / `admin` succeeds on a fresh stack; with `credentials: {user: u, password: p}` under `lgtm` on a fresh data volume, `u` / `p` succeeds and `admin` / `admin` fails. Visiting Grafana without logging in shows the login page (no anonymous access).
- AC8: Grafana lists Loki, Tempo and Mimir (Prometheus-compatible) data sources that work without any setup.
- AC9: A log record, a trace span and a metric sent over OTLP/HTTP to `127.0.0.1:4318` each become visible in Grafana (Loki, Tempo and Mimir respectively) within 30 seconds.
- AC10: The same holds for OTLP/gRPC on `127.0.0.1:4317`, and for a container on the stack network sending to `lgtm:4317` and `lgtm:4318`.
- AC12: Telemetry, dashboards and Grafana users survive `devstack down` and `devstack up`, and are gone after `devstack down --volumes` and `devstack up`.

Also, by user decision (2026-11-21): the image's metrics backend is Prometheus 3.16, not Mimir. AC8 is met by the provisioned Prometheus data source; assert that. Change the lgtm catalog description in internal/catalog/catalog.go to "Grafana LGTM: Grafana, Loki, Tempo, Prometheus and an OpenTelemetry collector" and update its unit test.

T1 review/QA left these for this task to prove against real Docker: the image's `/otel-lgtm/docker/healthcheck.sh` exists in 0.41.0 and the health check passes; `/data` is the right volume path (AC12 persistence); OTLP/gRPC export of logs and metrics (not only spans), both from the host on 127.0.0.1:4317 and from a container to lgtm:4317.

If a test exposes a defect in the T1 catalog entry, fix it in this task.

## Affected users and systems

internal/stack (integration tests, e.g. a new lgtm_integration_test.go), following internal/stack/superset_integration_test.go and integration_test.go.

## Constraints

Depends on T1 (lgtm catalog service) being merged. Tests run under the `integration` build tag only; plain `go test ./...` stays Docker-free.

## Out of scope

The catalog entry itself (T1), README (writer).

## Open questions

None
