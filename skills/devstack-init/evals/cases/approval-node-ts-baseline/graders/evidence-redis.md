---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for redis cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): package.json: dependency ioredis; .env.example: REDIS_URL=redis://localhost:6379; src/cache.ts: redis:// URL. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
