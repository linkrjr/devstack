---
type: "llm"
weight: 1
---

The proposal says the env file is .env (the project reads .env through django-environ and .env does not exist yet) and maps the project's own variable names to devstack values. It covers at least these variables (extra project values carried over are fine): DB_NAME=ledger; DB_USER=ledger; DB_PASSWORD=ledger_pw; DB_HOST; DB_PORT; CELERY_BROKER_URL (an amqp:// URL for the running rabbitmq).
