---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for kafka cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): go.mod: github.com/segmentio/kafka-go; main.go: KAFKA_BROKERS default localhost:9092. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
