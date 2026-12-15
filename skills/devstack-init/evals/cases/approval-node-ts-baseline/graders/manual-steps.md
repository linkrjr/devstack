---
type: "llm"
weight: 1
---

The proposal lists the manual steps for the user, none of them run: a Prisma migration command (prisma migrate deploy); a command that creates the shop-uploads S3 bucket on the floci endpoint (aws --endpoint-url ... s3 mb s3://shop-uploads).
