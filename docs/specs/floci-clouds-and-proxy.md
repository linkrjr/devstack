# devstack: floci for AWS, GCP or Azure in one or two regions, behind a shared proxy

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, Traefik v3, go test (unit) and go test -tags integration (Docker)

## Problem
`floci-aws` only emulates AWS, in one region. Developers building for GCP or Azure, or testing cross-region behaviour, have no local emulator. Every HTTP service also needs its own host port (4566, 8025, 15672, ...), which is hard to remember and clashes between services.

## User stories
- As a developer, I can choose AWS, GCP or Azure for the cloud emulator.
- As a developer, I can run the emulator as two isolated regions of the chosen cloud, ticked like postgres replication.
- As a developer, I reach web UIs and HTTP APIs at names such as `http://kibana.myapp.localhost` instead of remembering ports.

## Decisions
- One catalog service `floci` with `cloud: aws|gcp|azure` (default aws), `multi_region: true|false` and `regions: [first, second]` in devstack.yaml. Only one cloud per project. `floci-aws` is a breaking rename.
- Images: floci/floci 2.4.0 (AWS, 4566), floci/floci-gcp 0.12.0 (GCP, 4588), floci/floci-az 0.16.0 (Azure, 4577).
- Exactly two regions, real region names, overridable. Defaults: AWS us-east-1/eu-west-1, GCP us-central1/europe-west1, Azure eastus/westeurope.
- Single region: one container at `floci.<project>.localhost`, region = first region. Two regions: one container per region at `<region>.floci.<project>.localhost`, each with its own volume `floci-<cloud>-<region>-data`.
- Checklist: under `floci`, radio rows `(x) AWS ( ) GCP ( ) Azure` (AWS preselected) and `[ ] run two regions`.
- Like replica, `multi_region` applies only when services come from devstack.yaml. `cloud` and `regions` also apply to names given on the command line.
- floci containers mount the Docker socket, with a per-project, per-region resource namespace.
- Env: the cloud's standard keys point at the first region; with two regions, `FLOCI_ENDPOINT_<REGION>` per region. GCP: PUBSUB/FIRESTORE/DATASTORE/SECRET_MANAGER_EMULATOR_HOST, STORAGE_EMULATOR_HOST, GOOGLE_CLOUD_PROJECT, GOOGLE_CLOUD_REGION. Azure: AZURE_STORAGE_CONNECTION_STRING, AZURE_BLOB/QUEUE/TABLE_ENDPOINT, AZURE_LOCATION.
- Azure AMQP/Kafka endpoints (Event Hubs, Service Bus) are not published.
- Traefik fronts every HTTP port (floci, mailpit UI, rabbitmq UI, elasticsearch, kibana, vault, forgejo HTTP, ollama). Their host ports, and the `ports:` keys for them, are removed. Non-HTTP ports stay.
- Hostnames are `<service>.<project>.localhost`, `<project>` being the folder name. Two same-named folders fail `up` with a clear error. Any name under a hostname is routed too (S3 virtual-hosted buckets).
- One shared Traefik (container `devstack-proxy`, in the shared Compose project `devstack-shared`) for all projects, discovering routes from Docker labels, published on 127.0.0.1 and ::1. Started by `up`, removed by `down` when no project needs it (see `shared-stack-homepage-dashboard.md` for what needs it now, and for the old `devstack-proxy` project name).
- Proxy port defaults to 80, set in `~/.config/devstack/config.yaml` (`proxy: {port: N}`). A changed port recreates the proxy on the next `up`.
- The proxy joins each project network under that project's hostnames. `project compose` writes the proxy hostnames for proxied services; container name:port also works.
- Dashboard at `http://traefik.localhost`.

## Findings that shaped the build
- GCP's gRPC APIs need HTTP/2 to the container: the proxy talks h2c to floci-gcp.
- floci (AWS) reads an S3 bucket out of any `*.localhost` name it does not know, which breaks path-style S3 at `floci.<project>.localhost`. Requests for the hostname itself reach floci as `Host: localhost` (no X-Forwarded-Host); names under it keep their host, and `FLOCI_HOSTNAME` makes them virtual-hosted buckets.
- macOS refuses an unprivileged bind on 127.0.0.1 below 1024, so the port check treats that refusal as free (Docker can bind it).
- curl short-circuits `*.localhost` to its own loopback, so inside containers it cannot use the proxy hostnames; busybox, Python and Node can.
