---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for postgres cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): package.json: dependency pg; prisma/schema.prisma: provider postgresql; .env.example: PG_HOST, PG_PORT=15432, PG_USER, PG_PASSWORD, PG_DATABASE. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
