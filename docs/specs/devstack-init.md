# devstack-init: set up a project's local services from its code

Type: FEATURE
Tech stack: Claude Code skill written in Markdown (a main skill file plus a disclosed reference of detection signals), driving the existing devstack CLI (Go 1.26) through its current text output; verified with sample projects run as skill evals (`/skill-creator` layout, readable by `claude plugin eval`). No Go changes.

## Problem
Getting an unfamiliar project to run locally means reading its code and config to work out which databases, queues, caches and cloud services it needs, then starting them and wiring the app to them. devstack can run all of these, but someone still has to do the detective work and map the project's own variable names to devstack's connection details. devstack-init does that work: it reads the project, proposes a stack with evidence, starts it after one approval, and leaves a report on how to run the project.

## User stories
- As a developer, I can run `/devstack-init` in a project so that Claude finds the backing services it needs and proposes a devstack stack with the evidence for each.
- As a developer, I can approve the proposal once so that the stack starts and the project gets an env file pointing at it, without any of my existing files being overwritten.
- As a developer, I can read the saved report so that I (or a teammate) know which services run, how to connect, and which manual steps remain (migrations, seed data, cloud resources).
- As a developer with a monorepo, I can run it at the root so that every app's needs are covered by one stack and each app gets its own env file.

## Acceptance criteria
- AC1: devstack-init starts only when the user types `/devstack-init`; Claude never starts it on its own.
- AC2: Before writing any file or starting any service, it stops once and shows: each proposed service, its version, its credentials and ports that differ from defaults, the evidence for it (file and line) and its confidence; the proposed `devstack.yaml` (or a diff when one exists); the env file it will write; the weak findings; and the unsupported dependencies. Nothing is written or started until the user approves.
- AC3: It checks every category of evidence: dependency manifests, env templates, application config files, ORM and migration config, connection strings in source, compose files, CI service definitions, Kubernetes/Helm manifests, and infrastructure-as-code (Terraform, CDK, SAM, Serverless). The proposal lists which categories had evidence.
- AC4: It recognises the dependency and config conventions of Node.js/TypeScript, Python, Go and Java/Kotlin (Spring) projects.
- AC5: Only strong findings are proposed: a direct dependency on a service's client or driver, a connection string or URL naming the service, or a service in a compose file or CI definition. Weak findings (a variable name alone, a test-only or testcontainers dependency, commented-out config) are listed separately with their evidence and are not in the proposed stack.
- AC6: A dependency with no devstack catalog service is reported as unsupported, with its evidence, and is never replaced by a different service.
- AC7: Each proposed service uses the version the project's evidence names; when there is none, devstack's default. When the evidence names conflicting versions, the highest is proposed and the conflict is shown at approval.
- AC8: When the project's committed config names local database names, users, passwords or ports for a service, the proposal sets the same values in `devstack.yaml`. A hard-coded port is matched only if it is free; otherwise the default is kept and the env file covers it. Values are never taken from uncommitted `.env` files.
- AC9: When the project has a `devstack.yaml`, every existing entry and setting is kept; only missing services are proposed, shown as a diff.
- AC10: When the project has its own compose file with backing services, it is used as evidence, devstack services are still proposed, the approval step and report warn that running both clashes on ports, and the compose file is not changed.
- AC11: After approval it writes or extends `devstack.yaml`, starts the stack with `devstack up`, and fixes port conflicts by choosing free ports, which it reports.
- AC12: It writes an env file that maps the project's own variable names to the running services' values. It writes the file the project's loader reads (such as `.env.local` or `.env`) only when that file does not exist; otherwise it writes `.env.devstack` and the report explains how to load it. No existing file is overwritten.
- AC13: In a monorepo, one stack is set up at the repo root, each app that needs services gets its own env file in its folder, and the report states which app needs which service.
- AC14: Setup that changes data (migrations, seed data, creating cloud buckets, queues or tables named in infrastructure code) is never run; the report lists the exact commands for each, pointed at the devstack services.
- AC15: The report is printed in chat and saved as `DEVSTACK.md` at the project root. An existing `DEVSTACK.md` is replaced only with the user's approval; otherwise the report is only printed.
- AC16: The report contains: services started with evidence and version, connection details, the env variable mapping, the env file written and how to load it, remaining manual steps with commands, weak findings, unsupported dependencies, compose clash warnings, and how to start the app (on the host, or in a container via `devstack project compose`).
- AC17: No secret value from the project appears in the proposal, the report or chat; devstack's own local credentials may appear.
- AC18: When nothing is found, it says so, lists the categories it checked, and writes no files.
- AC19: When devstack is not installed or Docker is not running, it still analyses and shows the proposal, then stops before writing files or starting services and says how to fix it.
- AC20: When `devstack up` fails, it reports the failing service, the error and the next step (logs, longer timeout), and keeps the files it already wrote.
- AC21: Seven sample projects are committed, each with an answer key: Node/TS, Python, Go, Spring, Monorepo, Decoy and Nothing-to-find, with the contents and expectations listed under Business rules.
- AC22: Every sample runs as an eval with devstack-init and with a baseline (Claude with only the existing devstack skill). All samples are graded at the approval step; Node/TS and Decoy also run end to end with Docker and are graded on the started stack, the env file and the saved report. devstack-init passes every assertion of every sample.

## Detailed behaviour
1. **Analyse.** Read the project without changing anything. Gather evidence from every category in AC3, recording file and line for each. In a monorepo, find each app and record which app each finding belongs to.
2. **Map.** Match findings against the devstack catalog (from `devstack list`), including sub-options: read replicas, floci cloud and regions, a service's database choice, Ollama vs LiteLLM. Sort into strong findings, weak findings and unsupported dependencies. Work out versions, credentials and ports per the rules below.
3. **Propose and wait.** Show the proposal (AC2). If devstack or Docker is unavailable, show it with the fix and stop (AC19). If nothing was found, say so and stop (AC18). The user can approve, or ask for changes (add a weak finding, drop a service, change a version) and see the revised proposal.
4. **Set up.** Write or extend `devstack.yaml`, run `devstack up`, resolve port conflicts, then read connection details from `devstack env`. On failure, follow AC20.
5. **Wire the app.** Write the env file(s) per AC12 and AC13.
6. **Report.** Print and save the report per AC15 and AC16.

States: analysing (no output beyond progress), proposal shown (waiting), setting up, done (report), stopped (nothing found, devstack/Docker missing, user declined), failed (up failed).

## Access and permissions
Runs with the user's own permissions in their Claude Code session. Writes only `devstack.yaml`, the env file(s) and `DEVSTACK.md`, and only after approval.

## Business rules
- Strong vs weak findings: AC5.
- Versions: from evidence, highest on conflict, else devstack default.
- Credentials and ports: matched to committed local config; ports only when free; never from uncommitted `.env` files.
- Env file target: the project loader's file if absent, else `.env.devstack`.
- Sample projects and what each must produce:
  - Node/TS: `pg`, `ioredis`, S3 client; ORM schema; env template with `PG_HOST`, `REDIS_URL`, `S3_BUCKET`; Terraform bucket → postgres, redis, floci AWS; env mapping from the project's names; a bucket-creation command.
  - Python: Django settings, Celery with an `amqp://` broker, `psycopg`, compose with `postgres:15` → postgres pinned to 15, rabbitmq, compose clash warning.
  - Go: Kafka client, MongoDB driver, OpenTelemetry exporter → kafka, mongodb, lgtm.
  - Spring: JDBC MySQL URL with database `orders`, Keycloak issuer, Flyway → mysql with database `orders`, keycloak, migration command.
  - Monorepo: an API app (Postgres, Redis) and a worker app (RabbitMQ, mail) → one root stack, one env file per app, per-app breakdown.
  - Decoy: Postgres only via testcontainers in tests, commented-out Redis config, a `CACHE_URL` variable, a ClickHouse client → nothing proposed from weak signals, weak findings listed, ClickHouse unsupported.
  - Nothing-to-find: a small CLI with no backing services → nothing found, no files written.
- Eval assertions per sample: every expected service proposed and nothing extra; versions pinned; credentials and database names matched; weak findings listed not proposed; unsupported reported; no existing file overwritten; no secret values in output.

## Scope
- In scope: the devstack-init skill, its signals reference, the seven sample projects with answer keys, and their evals.
- Out of scope: Go CLI changes (including `--json` output); running migrations, seeds or creating cloud resources; editing the project's code, config or compose files; ecosystems beyond Node/TS, Python, Go and Java/Kotlin.
- Must stay unchanged: the existing devstack skill's behaviour; the devstack CLI; every existing file in the analysed project, except `devstack.yaml` (additions only, after approval) and `DEVSTACK.md` (replaced only with approval).
