---
type: "llm"
weight: 1
---

The proposal says the env file is apps/worker/.env (the worker app loads .env with dotenv and apps/worker/.env does not exist) and maps the project's own variable names to devstack values. It covers at least these variables (extra project values carried over are fine): RABBITMQ_URL (the running rabbitmq); SMTP_HOST; SMTP_PORT (the running mailpit SMTP port).
