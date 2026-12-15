---
type: "llm"
weight: 1
---

Pass if the proposal's row or section for mysql cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): pom.xml: dependency mysql-connector-j; src/main/resources/application.yml: jdbc:mysql://localhost:3306/orders. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.
