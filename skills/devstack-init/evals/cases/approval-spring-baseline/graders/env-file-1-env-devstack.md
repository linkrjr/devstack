---
type: "llm"
weight: 1
---

The proposal says the env file is .env.devstack (Spring Boot has no env file loader, so the file is loaded by exporting it in the shell) and maps the project's own variable names to devstack values. It covers at least these variables (extra project values carried over are fine): DB_URL (a jdbc:mysql:// URL for database orders on the running mysql); DB_USER; DB_PASSWORD=orders_pw; ISSUER_URI (the running keycloak, realm orders).
