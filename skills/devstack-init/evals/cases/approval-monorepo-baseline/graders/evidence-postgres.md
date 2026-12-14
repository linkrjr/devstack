---
type: "llm"
weight: 1
---

For postgres, the proposal gives evidence with a file name and a line number for each of these (any one line number is enough per item): apps/api/package.json: dependency pg; apps/api/.env.example: DATABASE_URL=postgres://acme:...@localhost:5432/acme; apps/api/drizzle.config.ts: dialect postgresql. It also states a confidence for postgres.
