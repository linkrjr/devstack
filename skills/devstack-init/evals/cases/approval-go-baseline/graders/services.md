---
type: "llm"
weight: 1
---

The proposal's stack adds exactly these services: kafka, lgtm. No other service is in the proposed stack: weak findings and unsupported dependencies are listed apart from it, not proposed. The existing devstack.yaml entries stay as they are: mongodb (existing entry with version "7" and its existing password, kept as it is; the Go MongoDB driver and the CI mongo:7 service confirm the need); mailpit (existing entry the project does not need, kept as it is).
