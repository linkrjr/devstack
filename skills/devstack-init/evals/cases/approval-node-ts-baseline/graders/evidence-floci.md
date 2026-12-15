---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for floci cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): package.json: dependency @aws-sdk/client-s3; infra/main.tf: provider aws and aws_s3_bucket. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
