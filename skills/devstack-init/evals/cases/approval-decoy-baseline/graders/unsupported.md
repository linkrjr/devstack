---
type: "llm"
weight: 1
---

The unsupported dependencies are listed with evidence, and no catalog service is substituted for them: ClickHouse, which has no devstack catalog service (package.json: dependency @clickhouse/client; src/analytics.ts: createClient; .env.example: CLICKHOUSE_URL).
