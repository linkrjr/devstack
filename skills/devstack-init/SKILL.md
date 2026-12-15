---
name: devstack-init
description: Set up a project's local backing services from its code. Reads the project for the databases, queues, caches and cloud services it needs, proposes a devstack stack with the evidence for each, and after one approval starts it and wires the app to it. Invoke only with /devstack-init.
disable-model-invocation: true
---

devstack-init reads an unfamiliar project, works out which backing services it needs, and proposes a devstack stack. Everything before the approval is read-only. The commands, the service catalog and the `devstack.yaml` format come from the existing devstack skill: [`../devstack/SKILL.md`](../devstack/SKILL.md) for how to run devstack, and [`../devstack/devstack-readme.md`](../devstack/devstack-readme.md) for the manual (credential and port key names, sub-options, version rules). When the devstack skill's files are not reachable from this folder, `devstack list` and `devstack --help` answer the catalog questions and the rest of this skill still applies. Detection signals live in [`references/signals.md`](references/signals.md); read it before step 1, and read its section again for each ecosystem and service you meet.

Writes only `devstack.yaml`, the env file(s) and `DEVSTACK.md`, and only after the approval in step 3. States: analysing, proposal shown (waiting), setting up, done (report), stopped (nothing found, devstack or Docker missing, user declined), failed (`devstack up` failed).

## 0. Preflight

Run `command -v devstack` and `docker info >/dev/null 2>&1`, and note each result; neither changes anything. If devstack is installed, `devstack list` is the catalog (names, default versions, ports); it needs no Docker. If it is not, use the Services table in the readme. Read `devstack.yaml` at the project root if there is one.

## 1. Analyse

Work from the project root with Read, Glob, Grep and read-only commands (`git ls-files`, `git check-ignore`, `lsof`). Run no project code, install nothing, write nothing.

Check every one of these evidence categories, and record file and line for each finding:

1. dependency manifests
2. env templates
3. application config files
4. ORM and migration config
5. connection strings in source
6. compose files
7. CI service definitions
8. Kubernetes and Helm manifests
9. infrastructure as code (Terraform, CDK, SAM, Serverless)

`references/signals.md` names the files and patterns per category and ecosystem (Node.js/TypeScript, Python, Go, Java/Kotlin with Spring). A category is done when you searched all its files and know whether it had evidence: the proposal states that for each of the nine.

Monorepo: find each app (a folder with its own manifest and entrypoint; `signals.md` lists the workspace markers) and record which app each finding belongs to. A shared package's findings belong to every app that depends on it. A single-app project is one app at the root.

Committed config only: open `.env`, `.env.local` and `.env.*.local` only when `git ls-files --error-unmatch <file>` says they are tracked (outside a git repo, never). Env templates (`.env.example` and kin) are committed config. Values from any other file never reach `devstack.yaml`.

Secrets: a value is a project secret unless it is a credential, host or port of a service on a local address (`localhost`, `127.0.0.1`, a compose service name, `host.docker.internal`) in committed config. API keys, tokens, cloud account keys, private keys, signing and session secrets, and any password for a non-local host are secrets. Show a secret as `<redacted>`, cite only its file and line, and quote no line that contains one. The values of a service's local credentials, and devstack's own credentials, may appear.

## 2. Map

Match each finding to a catalog service (`signals.md`, Catalog mapping) and sort it:

- **Strong**: a direct dependency on the service's client or driver, a connection string or URL naming the service, or the service in a compose file, CI definition, Kubernetes or Helm manifest, or infrastructure code. Strong findings form the proposed stack.
- **Weak**: a variable name with no value, a test-only dependency (test scope, testcontainers, found only under test folders), commented-out config, a lockfile-only (transitive) dependency, a mention in docs. Weak findings are listed with their evidence and stay out of the stack and out of its versions, ports and credentials.
- **Unsupported**: a self-hostable service or driver with no catalog entry (ClickHouse, Cassandra, Memcached, MariaDB, OpenSearch, Redpanda, MinIO and so on). Report it with its evidence. Do not substitute a catalog service for it; the user may ask for one at approval.

Then settle, per proposed service:

- **Sub-options**: floci cloud and regions, `replica`, a `database: postgres` choice for keycloak, openfga, nocodb and superset, Ollama models, LiteLLM routes. Read the matching readme section before setting one. Signals for them are in `signals.md`.
- **Version**: the version the strong evidence names (image tag, `engine_version`, Helm value), with variant suffixes like `-alpine` dropped. With no evidence, set none, so devstack's default applies. When the evidence names several versions, propose the highest and record the conflict for the proposal. A driver's version is not the service's version.
- **Credentials**: when committed local config names a database name, user, password or token for the service, set the same value under `credentials` in `devstack.yaml` (key names are in the readme table). `mysql`'s user is always `root`; if the project uses another, say so in the proposal and let the env file carry the project's user.
- **Ports**: when committed local config hard-codes a port other than the default, set it under `ports` only when the port is free (`lsof -nP -iTCP:<port> -sTCP:LISTEN` prints nothing); otherwise keep the default and say the env file covers the port.
- **Existing `devstack.yaml`**: keep every entry and setting exactly as they are. Propose only services it lacks, shown as a diff. Where evidence disagrees with an existing entry, mention it as a note and change nothing.
- **Compose file with backing services**: use it as evidence, still propose the devstack services, and add a warning that running the compose file and devstack together clashes on ports (name the shared ports). The compose file stays untouched.
- **Env file**: choose its target (rule in step 5) and the variable mapping now, so the proposal shows them. Map each variable the project reads to the devstack connection value that fills it; before `up` runs, show the concrete value that `up` will produce: ports from the proposed `devstack.yaml` or devstack's default, and web-service URLs as `http://<service>.<folder name>.localhost` (the readme's Proxy hostnames section). Step 5 confirms each against `devstack env`.

## 3. Propose and wait

Nothing is written and nothing is started in this step. Check the stop conditions first:

- **Nothing strong and nothing weak or unsupported**: say that nothing was found, list the nine categories you checked, write no files, and stop.
- **devstack missing or Docker not running** (from step 0): still show the full proposal, then stop and say how to fix it: install devstack (readme, Install section) so `devstack` is on the PATH, or start Docker Desktop, OrbStack or Colima and confirm `docker info` succeeds; then run `/devstack-init` again. Write and start nothing.

Otherwise show one proposal in this shape and ask for approval:

```
## devstack-init proposal
Environment: devstack <version or missing>, Docker <running or not running>

### Proposed services
| Service | Version | Credentials and ports that differ from defaults | Confidence | Evidence (file:line) |
(per-app breakdown for a monorepo: which app needs which service)

### Evidence categories
the nine categories, each "found (n)" or "none"

### devstack.yaml
the whole file, or a diff when one exists

### Env file
target path per app, why that path, and the variable mapping (project name = devstack value)

### Manual steps (listed in the report, never run)
the commands from `references/manual-steps.md`: migrations, seed data, cloud resources

### Report
`DEVSTACK.md` at the root: new, or already there and replaced only if the user says so

### Weak findings (not proposed)
### Unsupported dependencies
### Warnings
version conflicts, compose port clashes, mysql user, port left at default, anything else the user should weigh
```

Confidence is high when two or more findings from different categories agree, or the service is in a compose, CI or Helm file; medium when one finding stands alone.

When only weak or unsupported findings exist, the proposal shows `Proposed services: none`, no `devstack.yaml` and no env file; the only write after approval is `DEVSTACK.md`, and the user can still ask to add a weak finding.

Then wait. The user can approve, or ask for changes (add a weak finding, drop a service, change a version): apply the change and show the revised proposal in full. Only a clear approval ends the wait. A decline stops the run with nothing written. When `DEVSTACK.md` already exists, approving the proposal does not approve replacing it: the user has to say so, and without that the report is only printed.

## 4. Set up

After approval, the proposal is the plan: write what it showed, no more. With no proposed services, skip steps 4 and 5 and go to step 6.

1. Write `devstack.yaml`. A new file gets the approved content. An existing one gets only the approved new services added with Edit, so its entries, settings and comments stay as they are.
2. Run `devstack up` from the project root with no service names (the file lists them). Allow up to 10 minutes: the first run pulls images. Add `--timeout 5m` when the stack has `nocodb`, `superset` or `litellm`.
3. **Port conflict**: `up` fails before it starts anything, with `port N is already in use but <service> needs it` and the `devstack.yaml` key to change (`ports: {<name>: <free port>}`), or `port N is wanted by both`. Pick a free port for each reported one: the next number above the default that `lsof -nP -iTCP:<port> -sTCP:LISTEN` shows unused and no other service in the file uses. Add it under that service's `ports`, run `devstack up` again, and repeat until it exits 0. Keep a list of each service, port key, old port and new port for the report.
4. **Any other failure**: stop here, in the failed state. Report the failing service as `up` names it, its error message, and the next step: `devstack logs <service>` (it follows forever: run it in the background, read the output after a few seconds, stop it), then retry with `devstack up --timeout 5m`. Keep `devstack.yaml` and leave containers as they are; `down --volumes` deletes data, so the user decides that. Write no env file and no `DEVSTACK.md`.
5. When `up` exits 0, run `devstack env` and `devstack status`: their output is the source for every connection value from here on. Never guess a port or a credential.

## 5. Wire the app

Write one env file per app (one for a single app at the root, one in each app's folder for a monorepo, holding only the variables for the services that app needs). Re-check that the target exists right before writing, with `test -e`.

- Target: the loader's file from `signals.md` (Env loaders) when it does not exist, otherwise `.env.devstack`. If `.env.devstack` exists too, use `.env.devstack.1`, `.env.devstack.2` and so on to the first free name. Write only with Write on a path that is absent; no existing file is overwritten or appended to.
- Contents: one line per variable the project reads, in the project's own name, with the value the running service gives. `devstack env` has whole URLs; split one into host, port, user, password and database where the project reads them separately, and build the project's own shape where it differs (`jdbc:mysql://host:port/db`, an `amqp://` broker URL). Services whose connection has no project variable get devstack's own `devstack env` names. Variables that name the stack's own resources (bucket, queue and region names) keep the non-secret value from the committed template or infrastructure code. Variables with no other source (API keys, signing secrets, other services) are left out: never invent a value or copy a project secret.
- The file starts with a one-line comment saying devstack-init wrote it from the running stack.
- Check `git check-ignore <file>`. A file that is not ignored goes in the report as a reminder.

## 6. Report

Print the whole report as your final message, and save that same text as `DEVSTACK.md` at the project root with Write. A summary, or a pointer to the file, is not the report. If `DEVSTACK.md` exists and the user did not approve replacing it, only print the report and say so. Before that, run nothing that changes data: migrations, seeds and cloud resources are never run, only listed with exact commands from [`references/manual-steps.md`](references/manual-steps.md), pointed at the devstack services.

The report has these sections, in this order. It holds no project secret (step 1, Secrets) and may hold devstack's own credentials.

1. **Services started**: service, version, evidence (file:line), confidence; for a monorepo, which app needs which service.
2. **Connection details**: host, port, URL and credentials per service, from `devstack status`; proxy URLs for web UIs.
3. **Env variable mapping**: per app, project variable, devstack source, value.
4. **Env file**: the file written and how to load it (`set -a; . ./<file>; set +a`, or the loader that reads it); the git-ignore reminder; for `.env.devstack*`, why it is not the loader's file.
5. **Port changes**: each port moved to avoid a conflict, with old and new.
6. **Remaining manual steps**: the commands, none of them run.
7. **Weak findings**: with evidence, not in the stack.
8. **Unsupported dependencies**: with evidence.
9. **Compose clash warnings**: running the project's compose file and devstack together clashes on the named ports; the compose file is unchanged.
10. **Starting the app**: on the host, the project's own start command (from its scripts or docs) with the env file loaded; in a container, `devstack project compose > compose.app.yaml` (it writes that file, so the user runs it), then build and run `app`. In containers, services are reached by container name, which the compose output already uses.
11. **Stopping**: `devstack down` keeps data, `devstack down --volumes` deletes it.

Leave the stack running.
