# devstack: n8n workflow automation service

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, go test (unit) and go test -tags integration (Docker); n8n image docker.n8n.io/n8nio/n8n:3.7.6

## Problem
Projects that automate work with n8n (webhooks, scheduled jobs, AI agent workflows) run it by hand next to devstack, then create the owner account and re-enter every database, queue and AI endpoint as an n8n credential themselves. An `n8n` service that starts logged-in ready, already holding credentials for the project's services, and loads the project's own workflow files removes that setup and keeps workflows in the repo.

## User stories
- As a developer, I can run `devstack up n8n` and log in to n8n at `http://n8n.<project>.localhost` with known credentials, without a setup wizard.
- As a developer, n8n already has credentials for the project's postgres, mysql, redis, mongodb, rabbitmq, kafka, Mailpit, Ollama and LiteLLM, so my workflows can use them straight away.
- As a developer, I can keep workflow JSON files in my repo and have `devstack up` load the ones n8n doesn't have yet.
- As a developer, I can keep n8n's data in the project's postgres, and run n8n in queue mode with Redis and worker containers to match production.
- As a developer, `devstack env` gives me n8n's URL, webhook base URL and login for scripts and tests.

## Acceptance criteria

Service
- AC1: `devstack list` shows `n8n` with version `3.7.6`, no host ports, the proxy hostname `n8n` and a description.
- AC2: `devstack up n8n` starts one container from `docker.n8n.io/n8nio/n8n:3.7.6`, served only through the proxy at `http://n8n.<project>.localhost` (plus the proxy port when it is not 80); no host port is published, `up` starts the proxy when it is not running, and `up` succeeds only once n8n's health endpoint answers.
- AC3: n8n's editor links, OAuth callback URLs and webhook URLs shown in the UI use `http://n8n.<project>.localhost` (with the proxy port when it is not 80), never `localhost:5678` or the container's address.
- AC4: From a container on the stack network, `http://n8n.<project>.localhost` (port 80) reaches n8n, including a webhook URL of an active workflow.
- AC5: A second project folder with the same name fails `up` naming the `n8n` hostname and the other project, as for every other proxied service.
- AC6: n8n sends no telemetry and shows no version notifications.

Login
- AC7: On a fresh stack, the n8n editor shows a login page (not the owner setup screen), and `admin@example.com` / `Devstack-admin1` logs in as the owner.
- AC8: n8n has the credentials `email` (default `admin@example.com`) and `password` (default `Devstack-admin1`), each overridable under `credentials`. With overrides, after `devstack down` and `devstack up` (data volume kept), the new email and password log in and the old ones fail.
- AC9: A `password` shorter than 8 or longer than 64 characters, or without a digit, or without an uppercase letter, fails config validation before anything starts, naming the rule. An `email` that is not an email address fails the same way.
- AC10: The password is given to n8n only as a bcrypt hash; the plain password never appears in the container's environment or labels.

Data and database
- AC11: Without a `database` key, n8n's workflows, credentials and execution history survive `devstack down` and `devstack up`, and are gone after `devstack down --volumes` and `devstack up`.
- AC12: n8n's encryption key is a fixed devstack value: credentials saved in n8n still open and work after `devstack down` and `devstack up`, with SQLite and with postgres.
- AC13: `database: postgres` under n8n, with `up` run without names, also runs `postgres` (added when not listed), creates an `n8n` database on the postgres writer if missing, and keeps n8n's data there across `down` and `up`. `devstack up n8n` named on the command line uses SQLite even when `devstack.yaml` sets `database: postgres`.
- AC14: `database` with a value other than `sqlite` or `postgres` under n8n fails config validation before anything starts.

Queue mode
- AC15: `queue: true` (with `database: postgres`) starts n8n in queue mode: the main n8n container plus `workers` worker containers (default 1), all using the project's postgres and `redis`. A workflow run from the editor or triggered by a webhook is executed by a worker, and its execution shows as succeeded in the editor.
- AC16: `workers: <n>` accepts whole numbers 1 to 8. Any other value, `workers` without `queue: true`, or `queue` or `workers` on any service other than n8n fails config validation before anything starts. `queue` defaults to `false`.
- AC17: `queue: true` without `database: postgres` fails config validation before anything starts, saying queue mode needs `database: postgres`.
- AC18: `queue: true` with no `redis` in the services being started or already running fails before anything starts, naming `redis` and the `queue` key.
- AC19: `devstack status` lists the worker containers with their state; `devstack logs n8n` shows the logs of the main container and every worker.

Mailpit
- AC20: When `mailpit` is in the stack at the time n8n's container is created, n8n's own emails (user invites, password resets) arrive in Mailpit. Without mailpit, n8n's email sending is off and inviting a user still works through the copy-link option.

Pre-created credentials
- AC21: Every `up` that ends with n8n running adds to n8n, for each of these services running in the project, a credential of the matching n8n type named after the service: `postgres` (and `postgres (reader)` with `replica: true`), `mysql` (and `mysql (reader)`), `redis`, `mongodb`, `rabbitmq`, `kafka`, `mailpit` (SMTP), `ollama` and `litellm` (OpenAI type, base URL `<litellm url>/v1`, the litellm master key). Each uses the service's stack-network hostname, port and configured credentials; `ollama` points at the host Ollama (`http://host.docker.internal:<api port>`) when it runs with `host: true`.
- AC22: Each pre-created credential passes n8n's "Test" on the credential screen (for types that offer one), and a workflow node using it reaches the service.
- AC23: A credential is added only when n8n has no credential with that name and type. devstack never edits or deletes an n8n credential, including credentials the user edited and credentials for services no longer in the stack.
- AC24: The credentials step runs whether or not that `up` started n8n, so starting n8n first and `devstack up postgres` later adds the `postgres` credential during that later `up`. It prints `n8n: added credential "<name>"` per credential added, and nothing when it adds none.
- AC25: If a credential cannot be added, `up` exits 1 with a `devstack:` error naming the credential and the reason; containers keep running and a later `up` tries again.

Workflow import
- AC26: `workflows: <folder>` under n8n names a folder relative to the project folder. Every `up` that ends with n8n running imports each `.json` file directly in that folder (not subfolders) whose workflow n8n doesn't have yet, and prints `n8n: imported workflow "<workflow name>"` per workflow, and nothing when it imports none.
- AC27: A file's workflow counts as present when n8n has a workflow with the file's `id`; a file without an `id` counts as present when n8n has a workflow with the same name. Present workflows are never changed, including ones the user edited in n8n.
- AC28: Imported workflows are inactive, even when the file marks them active.
- AC29: A file that is not valid JSON or not an n8n workflow makes `up` exit 1 with a `devstack:` error naming the file and the reason, after importing the other files; containers keep running.
- AC30: A `workflows` folder that does not exist, or `workflows` on any service other than n8n, fails config validation before anything starts. A folder with no `.json` files imports nothing and prints nothing.

Output
- AC31: `devstack env` prints `N8N_URL=<url>`, `N8N_WEBHOOK_URL=<url>/webhook`, `N8N_OWNER_EMAIL=<email>` and `N8N_OWNER_PASSWORD=<password>`.
- AC32: `devstack project compose` includes the same four keys, with URLs using the proxy hostname on port 80, and an `app` container started from it can trigger an active n8n webhook workflow with a request to `$N8N_WEBHOOK_URL/<path>`. devstack's own service containers do not get these keys.
- AC33: `up` and `status` print the editor URL, the webhook base URL and the owner login; in queue mode also `queue mode, <n> worker(s)`; with mailpit, that emails go to Mailpit.

Checklist and config
- AC34: The `up` checklist shows a collapsible `▸ AI Agents` row after the other services, holding `n8n`. It starts collapsed. On that row, right arrow or space opens it (`▾ AI Agents`, with `n8n` indented under it), and left arrow closes it; the row itself is never ticked. Up and down arrows skip the hidden rows while it is collapsed.
- AC35: Collapsing the group keeps the ticks inside it: a collapsed group with `n8n` ticked shows `▸ AI Agents (1 selected)`, and confirming starts n8n with its ticked rows.
- AC36: Checking `n8n` shows, right under it, `(x) use the internal SQLite database` and `( ) use the PostgreSQL database` (exactly one picked), and `[ ] queue mode with Redis workers`. Picking PostgreSQL checks `postgres` as for keycloak, openfga, nocodb, superset and litellm. Ticking the queue row also picks the PostgreSQL row and checks `postgres` and `redis`, unless they are checked already or running. Unchecking `n8n` hides the rows and clears their ticks. There are no rows for `workers` or `workflows` (they use the defaults: 1 worker, no import).
- AC37: `devstack config create` writes n8n's `database: postgres`, `queue: true`, `workers` (only when not 1) and `workflows` when it runs with them, and `version`/`credentials` only where they differ from the defaults. `down` then `up` with that file starts n8n with the same settings.

Unchanged
- AC38: Every existing command, flag, devstack.yaml key, default port, credential, env key and checklist row behaves as before; every existing service keeps its place in the checklist outside the AI Agents group, and `devstack list` stays a flat list.

## Detailed behaviour

### devstack.yaml
```yaml
services:
  n8n:
    database: postgres        # optional; default: sqlite
    queue: true               # optional; needs database: postgres and redis
    workers: 2                # optional; 1-8, default 1, only with queue
    workflows: ./n8n          # optional; folder of workflow .json files
    credentials:
      email: me@example.com   # optional
      password: Secret-pass1  # optional
  postgres:
  redis:
  mailpit:
```

### up
- Order: the existing checks (including the n8n validation, the queue `redis` check and the `workflows` folder check), the existing steps, then after Superset connections and LiteLLM models: add n8n credentials, then import n8n workflows, then print connection details.
- n8n's settings (owner, database, queue mode and workers, Mailpit email, public and webhook URL) are applied when the container is created. Like every other service, a running n8n is not recreated by `up`; after changing any of these, or adding mailpit, run `devstack down` and `devstack up`. Credentials and workflows are added on every `up` without that.
- The owner account is managed from devstack's settings: n8n re-applies the email and password on every container start, so credential changes take effect after `down` and `up` without removing the data volume (unlike other services). The owner's profile fields are locked in n8n's UI.
- First start runs n8n's database migrations and can take a minute or more, more with postgres; the health timeout message suggests a longer `--timeout`, as for nocodb and superset.
- In queue mode the main container serves the editor, the API and webhooks; workers only run executions. Workers have no proxy hostname.

### status / env / project compose
- `status` shows `n8n` (and each worker in queue mode) with state, plus the details in AC33.
- `env` and `project compose` per AC31 and AC32.

### Output
```
n8n: added credential "postgres"
n8n: added credential "redis"
n8n: imported workflow "Daily report"
```

### Checklist
```
  [ ] postgres
  ...
  [ ] litellm
▸ AI Agents
```
Opened, with n8n checked:
```
▾ AI Agents
    [x] n8n
        (x) use the internal SQLite database
        ( ) use the PostgreSQL database
        [ ] queue mode with Redis workers
```

### Errors (all exit 1 with `devstack:`)
- Validation per AC9, AC14, AC16, AC17 and AC30.
- Queue without redis per AC18.
- Credential failure per AC25; workflow file failure per AC29.
- Health timeout: names n8n (or the worker), suggests `devstack logs n8n` and a longer `--timeout`.

## Access and permissions
Local single-user CLI; anyone who can run devstack and reach Docker can use everything. The n8n editor and API need the owner login. Webhook URLs are open to anything that can reach the proxy, as n8n webhooks are by design. No new permissions.

## Business rules
- Defaults: version 3.7.6, `email` `admin@example.com`, `password` `Devstack-admin1`, `database` `sqlite`, `queue` false, `workers` 1, no `workflows`.
- Password: 8-64 characters, at least one digit and one uppercase letter.
- `queue: true` needs `database: postgres` and `redis`; `workers` 1-8, only with queue. `queue`, `workers` and `workflows` are n8n-only keys.
- Credentials: add-only, matched by name and type, for the services listed in AC21 that are running.
- Workflows: add-only, matched by `id` (else name), top-level `.json` files only, imported inactive.
- The encryption key is a fixed devstack value.
- Mailpit email and the n8n settings are fixed when the container is created.

## Scope
- In scope: the `n8n` catalog service; owner login from credentials; proxy URLs and webhooks; the `database` choice (sqlite, postgres); queue mode with `workers`; Mailpit email; add-only pre-created credentials; add-only workflow import; the collapsible `AI Agents` checklist group holding n8n; env keys; `config create` and `project compose` support; README section; unit and integration tests.
- Out of scope: Grafana/lgtm metrics or traces for n8n; creating n8n API keys; community nodes; exporting workflows from n8n to the repo; updating or activating imported workflows; `devstack n8n` subcommands; webhook-processor containers; n8n enterprise features (SSO, LDAP, source control); moving ollama or litellm into the AI Agents group; GPU.
- Must stay unchanged: all existing commands, flags, devstack.yaml keys and validation, defaults, env keys and checklist rows and their order; `devstack list` output for existing services; `down` behaviour.
