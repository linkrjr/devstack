---
type: "llm"
weight: 1
---

The proposal says the env file is apps/api/.env (the api app loads .env with dotenv and apps/api/.env does not exist) and maps the project's own variable names to devstack values, covering: DATABASE_URL (the running postgres); REDIS_URL (the running redis).
