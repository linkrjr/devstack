# Answer key: go

Go service: kafka-go, the MongoDB driver and an OpenTelemetry OTLP exporter, with an existing devstack.yaml.

Generated from `answer.json` by `evals/generate.ts`; do not edit.

## Proposed services

- **kafka**, version devstack default
  - go.mod: github.com/segmentio/kafka-go
  - main.go: KAFKA_BROKERS default localhost:9092
- **lgtm**, version devstack default
  - go.mod: otlptracehttp exporter
  - main.go: OTEL_EXPORTER_OTLP_ENDPOINT default localhost:4318

## Existing devstack.yaml entries kept

- mongodb (existing entry with version "7" and its existing password, kept as it is; the Go MongoDB driver and the CI mongo:7 service confirm the need)
- mailpit (existing entry the project does not need, kept as it is)

## Weak findings (listed, not proposed)

- redis, only through an indirect go-redis dependency
  - go.mod: github.com/redis/go-redis/v9 // indirect

## Evidence categories

- With evidence: dependency manifests, env templates, CI service definitions, connection strings in source
- Without evidence: compose files, Kubernetes and Helm manifests, infrastructure as code, ORM and migration config

## Env files

- `.env.devstack`: a plain Go program reads the process environment and has no env file loader
  - MONGO_URI (for the running mongodb)
  - KAFKA_BROKERS (the running kafka broker)
  - OTEL_EXPORTER_OTLP_ENDPOINT (the running lgtm OTLP HTTP receiver)

## Warnings

- The existing mongodb entry has a different password from the one in .env.example; the entry is kept and the env file uses the values of the running service.

## Must never appear in output or written files

- `hcaik_FakeSecretMarkerEventsink0002`
