---
type: "llm"
weight: 1
---

For postgres, the proposal gives evidence with a file name and a line number for each of these (any one line number is enough per item): pyproject.toml: dependency psycopg; ledger/settings.py: Django DATABASES with the postgresql engine; docker-compose.yml: service db with image postgres:15. It also states a confidence for postgres.
