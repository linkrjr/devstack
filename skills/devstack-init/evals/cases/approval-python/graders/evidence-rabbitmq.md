---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for rabbitmq cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): ledger/settings.py: CELERY_BROKER_URL amqp://ledger:...@localhost:5672; pyproject.toml: dependency celery. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
