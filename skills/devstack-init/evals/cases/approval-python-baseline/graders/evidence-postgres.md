---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for postgres cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): pyproject.toml: dependency psycopg; ledger/settings.py: Django DATABASES with the postgresql engine; docker-compose.yml: service db with image postgres:15. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
