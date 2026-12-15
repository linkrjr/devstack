---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for redis cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): apps/api/package.json: dependency ioredis; apps/api/.env.example: REDIS_URL. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
