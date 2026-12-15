---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for mailpit cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): apps/worker/package.json: dependency nodemailer; apps/worker/.env.example: SMTP_HOST=localhost, SMTP_PORT=1025. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
