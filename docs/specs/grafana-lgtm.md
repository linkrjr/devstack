# Grafana LGTM observability service

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, go test (unit) and go test -tags integration (Docker)

## Problem
devstack has no place for an app's OpenTelemetry logs, traces and metrics, so developers either run Grafana, Loki, Tempo and Prometheus by hand or ship nothing locally. One `lgtm` service that accepts OTLP on the standard ports and shows everything in Grafana, served through the shared Traefik proxy like the other web UIs, makes local observability a single `devstack up`.

## User stories
- As a developer, I can run `devstack up lgtm` and point my app's OpenTelemetry SDK at its defaults, and see my app's logs, traces and metrics in Grafana.
- As a developer, I open Grafana at `http://grafana.<project>.localhost` through the shared proxy, log in with known credentials, and find Loki, Tempo and Prometheus already set up as data sources.
- As a developer, containers on the stack network (such as the `app` from `devstack project compose`) can send telemetry to `lgtm` and reach Grafana by the same hostname.
- As a developer, `devstack env` gives me the OTLP endpoint and Grafana login.

## Acceptance criteria
- AC1: `devstack list` shows an `lgtm` row with version 0.41.0, host ports `otlp_grpc: 4317` and `otlp_http: 4318`, proxy hostname `grafana`, and a description.
- AC2: `devstack up lgtm` succeeds only when it is healthy and ready to receive OTLP, and prints connection details.
- AC3: Through the Traefik proxy, `http://grafana.<project>.localhost` shows the Grafana login page; no host port is published for Grafana.
- AC4: With the proxy on another port (`~/.config/devstack/config.yaml` `proxy.port: 8080`), Grafana answers at `http://grafana.<project>.localhost:8080`, and Grafana's own redirects and links (login redirect, share links) use that hostname and port.
- AC5: From a container on the stack network, `http://grafana.<project>.localhost` (port 80) reaches Grafana, the same as the other proxied services.
- AC6: Grafana's redirects and links never point at the container's internal address or at `localhost:3000`.
- AC7: Logging in with `admin` / `admin` succeeds on a fresh stack; with `credentials: {user: u, password: p}` under `lgtm` on a fresh data volume, `u` / `p` succeeds and `admin` / `admin` fails. Visiting Grafana without logging in shows the login page (no anonymous access).
- AC8: Grafana lists Loki, Tempo and Prometheus data sources (grafana/otel-lgtm 0.41.0 stores metrics in Prometheus, not Mimir) that work without any setup.
- AC9: A log record, a trace span and a metric sent over OTLP/HTTP to `127.0.0.1:4318` each become visible in Grafana (Loki, Tempo and Prometheus respectively) within 30 seconds.
- AC10: The same holds for OTLP/gRPC on `127.0.0.1:4317`, and for a container on the stack network sending to `lgtm:4317` and `lgtm:4318`.
- AC11: `ports: {otlp_grpc: N, otlp_http: M}` under `lgtm` moves the host ports; a port that is already in use or wanted by another service fails `up` before anything starts, naming the port, the service and the key.
- AC12: Telemetry, dashboards and Grafana users survive `devstack down` and `devstack up`, and are gone after `devstack down --volumes` and `devstack up`. Accepted limitation: traces ingested roughly the last minute or two before `devstack down` can be lost, because Tempo does not flush recent traces on SIGTERM; logs, metrics, dashboards and users survive.
- AC13: `devstack env` prints `GRAFANA_URL`, `GRAFANA_ADMIN`, `GRAFANA_ADMIN_PASSWORD`, `OTEL_EXPORTER_OTLP_ENDPOINT` (`http://localhost:<otlp_http>`) and `OTEL_EXPORTER_OTLP_PROTOCOL` (`http/protobuf`).
- AC14: `devstack status`, `devstack logs lgtm`, `devstack config create` and the `up` checklist handle `lgtm` like any other service.
- AC15: Keys under `lgtm` other than `version`, `ports` and `credentials` fail as config errors before anything starts.
- AC16: The logs, metrics and state of other stack services are not sent to `lgtm`.
- AC17: All existing services, ports, credentials, hostnames and `env` keys behave as before.

## Detailed behaviour

### list
One new row: `lgtm`, version 0.41.0, host ports `otlp_grpc: 4317`, `otlp_http: 4318`, proxy hostname `grafana`, description "Grafana LGTM: Grafana, Loki, Tempo, Prometheus and an OpenTelemetry collector".

### up
- Runs Grafana's official all-in-one OpenTelemetry LGTM image as one container named `lgtm`, the way `elk` runs three components as one service.
- Grafana is served only through the shared Traefik proxy at `http://grafana.<project>.localhost` (with the proxy port when it is not 80), like every other web UI. Grafana is configured with that public URL, so its redirects, links and login flow stay on the proxy hostname. `up` starts the proxy when needed, as for any service with a hostname.
- OTLP gRPC and HTTP are published on `127.0.0.1` host ports (defaults 4317 and 4318), and reachable on the stack network at `lgtm:4317` and `lgtm:4318`. They are not served through the proxy.
- The Grafana admin account comes from `user` and `password` when the data volume is first created. Anonymous access is off.
- Loki, Tempo and Prometheus data sources are provisioned in Grafana.
- Health: `up` waits until Grafana and the OTLP receivers are ready. Port preflight checks both OTLP ports.
- Only telemetry an app sends over OTLP is collected. Nothing is scraped or tailed from other stack containers.

### Connection details (up and status)
- Grafana: `http://grafana.<project>.localhost`
- User and Password: the Grafana admin credentials.
- OTLP gRPC: `localhost:<otlp_grpc>`; OTLP HTTP: `http://localhost:<otlp_http>`.

### status
Same states as other services.

### env
| Key | Value |
|---|---|
| `GRAFANA_URL` | `http://grafana.<project>.localhost` (with the proxy port when not 80) |
| `GRAFANA_ADMIN` | Grafana admin user |
| `GRAFANA_ADMIN_PASSWORD` | Grafana admin password |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://localhost:<otlp_http>` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` |

### logs
`devstack logs lgtm` follows the container's logs.

### config create
Writes `lgtm:` with `version`, `ports` and `credentials` only where they differ from the defaults.

### Data
`lgtm-data` volume holds telemetry, dashboards and Grafana users; kept across `down`, removed by `down --volumes`. Retention is the image's default.

### Error states
- Unknown keys, empty credentials and out-of-range ports fail as config errors before anything starts.
- A busy OTLP port fails `up` before anything starts.
- Not healthy in time: `up` names `lgtm` and suggests `devstack logs lgtm` and checking Docker's memory, as for other services.

## Access and permissions
Local-only developer tool. Grafana is reachable only through the proxy on loopback and requires login. OTLP ports are bound to `127.0.0.1` and accept data without authentication.

## Business rules
- Default version: 0.41.0 (`version` picks another official tag).
- Default credentials: `user`=admin, `password`=admin; both overridable and non-empty.
- Port keys: `otlp_grpc` (default 4317), `otlp_http` (default 4318); 1-65535.
- Proxy hostname: `grafana`. Hostname conflicts with another project follow the existing proxy rules.

## Scope
- In scope: the `lgtm` catalog service, Grafana through Traefik, OTLP host ports, Grafana login, provisioned data sources, `list`, `up`, checklist, `status`, `env`, `logs`, `config create`, README updates.
- Out of scope: separate Grafana/Loki/Tempo/Prometheus/collector services, shipping stack container logs, exporters for postgres/mysql/redis etc., alerting and notifications, profiling UI beyond what the image shows, running on `devstack swarm`, linking Superset to Grafana.
- Must stay unchanged: every existing service, its ports, credentials, hostnames and `env` keys; the shared proxy's behaviour for existing services; `devstack swarm`.
