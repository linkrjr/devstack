---
type: "llm"
weight: 1
---

The proposal says the env file is .env.devstack (the project loads .env with dotenv and .env already exists, so it is not touched) and maps the project's own variable names to devstack values. It covers at least these variables (extra project values carried over are fine): PG_HOST; PG_PORT=15432; PG_USER=shop; PG_PASSWORD=shop_local_pw; PG_DATABASE=shopdb; REDIS_URL; AWS_ENDPOINT_URL (the floci endpoint); S3_BUCKET=shop-uploads.
