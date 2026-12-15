---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for postgres cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): apps/api/package.json: dependency pg; apps/api/.env.example: DATABASE_URL=postgres://acme:...@localhost:5432/acme; apps/api/drizzle.config.ts: dialect postgresql. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
