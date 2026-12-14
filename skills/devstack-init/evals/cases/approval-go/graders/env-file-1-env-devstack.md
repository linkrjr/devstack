---
type: "llm"
weight: 1
---

The proposal says the env file is .env.devstack (a plain Go program reads the process environment and has no env file loader) and maps the project's own variable names to devstack values, covering: MONGO_URI (for the running mongodb); KAFKA_BROKERS (the running kafka broker); OTEL_EXPORTER_OTLP_ENDPOINT (the running lgtm OTLP HTTP receiver).
