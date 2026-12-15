---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for rabbitmq cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): apps/worker/package.json: dependency amqplib; apps/worker/.env.example: RABBITMQ_URL=amqp://acme:...@localhost:5672. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
