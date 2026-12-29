# devstack: Activepieces workflow automation service

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, go test (unit) and go test -tags integration (Docker); Activepieces image activepieces/activepieces:0.95.0

## Problem
Projects that automate work with Activepieces run it by hand next to devstack, then sign up an admin and re-enter every database, queue and mail server as an Activepieces connection. An `activepieces` service, set up the way devstack already sets up n8n, starts ready to log in, already holds connections for the project's services, and loads the project's own flow files, so flows live in the repo.

## User stories
- As a developer, I can run `devstack up activepieces` and log in at `http://activepieces.<project>.localhost` with known credentials, without a sign-up screen.
- As a developer, Activepieces already has connections for the project's postgres, mysql, mongodb, rabbitmq, kafka and Mailpit, so my flows can use them straight away.
- As a developer, I can keep flow JSON files in my repo and have `devstack up` load the ones Activepieces doesn't have yet.
- As a developer, I can keep Activepieces' data in the project's postgres and run it with Redis and worker containers to match production.
- As a developer, `devstack env` gives me Activepieces' URL, webhook base URL and login for scripts and tests.

## Acceptance criteria

Service
- AC1: `devstack list` shows `activepieces` with version `0.95.0`, no host ports, the proxy hostname `activepieces` and a description.
- AC2: `devstack up activepieces` starts one container from `activepieces/activepieces:0.95.0`, served only through the proxy at `http://activepieces.<project>.localhost` (plus the proxy port when it is not 80); no host port is published, `up` starts the proxy when it is not running, and `up` succeeds only once Activepieces' health endpoint answers.
- AC3: Webhook URLs, OAuth redirect URLs and links shown in the Activepieces UI use `http://activepieces.<project>.localhost` (with the proxy port when it is not 80), never `localhost:<port>` or the container's address.
- AC4: From a container on the stack network, `http://activepieces.<project>.localhost` (port 80) reaches Activepieces, including the webhook URL of an enabled flow.
- AC5: A second project folder with the same name fails `up` naming the `activepieces` hostname and the other project, as for every other proxied service.
- AC6: Activepieces starts with telemetry turned off.

Login
- AC7: On a fresh stack, after `up`, the Activepieces UI shows a sign-in page (not a sign-up screen), and `admin@example.com` / `Devstack-admin1` signs in as the platform admin.
- AC8: Activepieces has the credentials `email` (default `admin@example.com`) and `password` (default `Devstack-admin1`), each overridable under `credentials`. With overrides on a fresh data volume, the overridden email and password sign in and the defaults do not.
- AC9: devstack creates the admin only when Activepieces has no user yet. When the configured email and password no longer sign in on an existing data volume (credentials changed after the first `up`), `up` prints `activepieces: the admin login in devstack.yaml applies only to a new data volume; run devstack down --volumes to reset`, leaves the existing admin unchanged, skips connections and flow import, and exits 0.
- AC10: A `password` shorter than 8 or longer than 64 characters, or without a lowercase letter, an uppercase letter, a digit or a special character, fails config validation before anything starts, naming the rule. An `email` that is not an email address fails the same way.

Data and database
- AC11: Without a `database` key, Activepieces runs in one container on its embedded PGlite database and in-memory queue; its flows, connections and run history survive `devstack down` and `devstack up`, and are gone after `devstack down --volumes` and `devstack up`.
- AC12: Activepieces' encryption key and JWT secret are fixed devstack values: connections saved in Activepieces still open and work, and a signed-in browser session stays valid, after `devstack down` and `devstack up`, with PGlite and with postgres.
- AC13: `database: postgres` under activepieces, with `up` run without names, also runs `postgres` (added when not listed), creates an `activepieces` database on the postgres writer if missing, and keeps Activepieces' data there across `down` and `up`. `devstack up activepieces` named on the command line uses PGlite even when `devstack.yaml` sets `database: postgres`.
- AC14: `database` with a value other than `pglite` or `postgres` under activepieces fails config validation before anything starts.

Queue mode
- AC15: `queue: true` (with `database: postgres`) starts Activepieces with the project's `redis` as its queue: the main container serving the UI, API and webhooks, plus `workers` worker containers (default 1) that run the flows. A flow tested from the builder or triggered by a webhook is run by a worker, and its run shows as succeeded in the UI.
- AC16: `workers: <n>` accepts whole numbers 1 to 8. Any other value or `workers` without `queue: true` fails config validation before anything starts. `queue` defaults to `false`. `queue` and `workers` are accepted only on n8n and activepieces; on any other service they fail config validation.
- AC17: `queue: true` without `database: postgres` fails config validation before anything starts, saying queue mode needs `database: postgres`.
- AC18: `queue: true` with no `redis` in the services being started or already running fails before anything starts, naming `redis` and the `queue` key.
- AC19: `devstack status` lists the worker containers with their state; `devstack logs activepieces` shows the logs of the main container and every worker.

Mailpit
- AC20: When `mailpit` is in the stack at the time Activepieces' container is created, Activepieces' own emails (user invitations, password resets) arrive in Mailpit. Without mailpit, Activepieces' email sending is off and the UI still starts and signs in.

Pre-created connections
- AC21: Every `up` that ends with Activepieces running and signed in adds to the admin's project, for each of these services running in the project, a connection for the matching Activepieces piece named after the service: `postgres` (and `postgres (reader)` with `replica: true`), `mysql` (and `mysql (reader)`), `mongodb`, `rabbitmq`, `kafka` and `mailpit` (SMTP piece). Each uses the service's stack-network hostname, port and configured credentials. No connection is added for redis, ollama, litellm or any other service.
- AC22: Each pre-created connection is accepted by Activepieces' own validation when saved, and a flow step using it reaches the service.
- AC23: A connection is added only when the project has no connection with that name for that piece. devstack never edits or deletes a connection, including connections the user edited and connections for services no longer in the stack.
- AC24: The connections step runs whether or not that `up` started Activepieces, so starting Activepieces first and `devstack up postgres` later adds the `postgres` connection during that later `up`. It prints `activepieces: added connection "<name>"` per connection added, and nothing when it adds none.
- AC25: If a connection cannot be added (including when its piece cannot be loaded, e.g. with no internet access), `up` exits 1 with a `devstack:` error naming the connection and the reason; containers keep running and a later `up` tries again.

Flow import
- AC26: `flows: <folder>` under activepieces names a folder relative to the project folder. Every `up` that ends with Activepieces running and signed in imports, into the admin's project, each `.json` file directly in that folder (not subfolders) whose flow the project doesn't have yet, and prints `activepieces: imported flow "<flow name>"` per flow, and nothing when it imports none.
- AC27: A file's flow counts as present when the project has a flow with the file's display name. Present flows are never changed, including ones the user edited.
- AC28: Imported flows are disabled (not published or turned on), even when the file was exported from an enabled flow.
- AC29: A file that is not valid JSON or not an Activepieces flow export makes `up` exit 1 with a `devstack:` error naming the file and the reason, after importing the other files; containers keep running.
- AC30: A `flows` folder that does not exist, or `flows` on any service other than activepieces, fails config validation before anything starts. A folder with no `.json` files imports nothing and prints nothing.

Output
- AC31: `devstack env` prints `ACTIVEPIECES_URL=<url>`, `ACTIVEPIECES_WEBHOOK_URL=<url>/api/v1/webhooks`, `ACTIVEPIECES_ADMIN_EMAIL=<email>` and `ACTIVEPIECES_ADMIN_PASSWORD=<password>`.
- AC32: `devstack project compose` includes the same four keys, with URLs using the proxy hostname on port 80, and an `app` container started from it can trigger an enabled Activepieces webhook flow with a request to `$ACTIVEPIECES_WEBHOOK_URL/<flow id>`. devstack's own service containers do not get these keys.
- AC33: `up` and `status` print the UI URL with the admin login and the webhook base URL; in queue mode also `queue mode, <n> worker(s)`; with mailpit, that emails go to Mailpit.

Checklist and config
- AC34: The `up` checklist's `AI Agents` group holds `n8n` then `activepieces`; the group's open/close, `(<n> selected)` count and arrow-key behaviour are as for n8n alone.
- AC35: Checking `activepieces` shows, right under it, `(x) use the embedded PGlite database` and `( ) use the PostgreSQL database` (exactly one picked), and `[ ] queue mode with Redis workers`. Picking PostgreSQL checks `postgres` as for n8n. Ticking the queue row also picks the PostgreSQL row and checks `postgres` and `redis`, unless they are checked already or running. Unchecking `activepieces` hides the rows and clears their ticks. There are no rows for `workers` or `flows` (defaults: 1 worker, no import).
- AC36: `devstack config create` writes activepieces' `database: postgres`, `queue: true`, `workers` (only when not 1) and `flows` when it runs with them, and `version`/`credentials` only where they differ from the defaults. `down` then `up` with that file starts Activepieces with the same settings.
- AC37: n8n and activepieces can run in the same project at the same time, each with its own data, and with `queue: true` on both sharing the project's redis without interfering.

Docs
- AC38: The README has an Activepieces section covering the devstack.yaml keys, login, database and queue mode, connections, flow import, Mailpit and env keys; the devstack Claude Code skill lists `activepieces` among the services.

Unchanged
- AC39: Every existing command, flag, devstack.yaml key, default port, credential, env key and checklist row behaves as before, including every n8n behaviour; `devstack list` stays a flat list.

## Detailed behaviour

### devstack.yaml
```yaml
services:
  activepieces:
    database: postgres        # optional; pglite (default) or postgres
    queue: true               # optional; needs database: postgres and redis
    workers: 2                # optional; 1-8, default 1, only with queue
    flows: ./activepieces     # optional; folder of flow .json files
    credentials:
      email: me@example.com   # optional
      password: Secret-pass1! # optional
  postgres:
  redis:
  mailpit:
```

### up
- Order: the existing checks (including the activepieces validation, the queue `redis` check and the `flows` folder check), the existing steps (including n8n's), then: create the Activepieces admin if it has no user, add Activepieces connections, import Activepieces flows, then print connection details.
- The admin is created once, through Activepieces' own sign-up, with the configured email and password and the name `Devstack Admin`. Activepieces cannot re-apply a login from settings, so later credential changes take effect only on a new data volume (AC9).
- Activepieces' settings (database, queue mode and workers, Mailpit email, public URL) are applied when the container is created. Like every other service, a running Activepieces is not recreated by `up`; after changing any of these, or adding mailpit, run `devstack down` and `devstack up`. Connections and flows are added on every `up` without that.
- First start runs database migrations and loads pieces and can take a minute or more; the health timeout message suggests a longer `--timeout`, as for n8n.
- Workers have no proxy hostname.

### Output
```
activepieces: added connection "postgres"
activepieces: added connection "mailpit"
activepieces: imported flow "Daily report"
```

### Checklist
Opened, with activepieces checked:
```
▾ AI Agents
    [ ] n8n
    [x] activepieces
        (x) use the embedded PGlite database
        ( ) use the PostgreSQL database
        [ ] queue mode with Redis workers
```

### Errors (all exit 1 with `devstack:`)
- Validation per AC10, AC14, AC16, AC17 and AC30.
- Queue without redis per AC18.
- Connection failure per AC25; flow file failure per AC29.
- Health timeout: names activepieces (or the worker), suggests `devstack logs activepieces` and a longer `--timeout`.

## Access and permissions
Local single-user CLI; anyone who can run devstack and reach Docker can use everything. The Activepieces UI and API need the admin login. Webhook URLs are open to anything that can reach the proxy, as Activepieces webhooks are by design. No new permissions.

## Business rules
- Defaults: version 0.95.0, `email` `admin@example.com`, `password` `Devstack-admin1`, `database` `pglite`, `queue` false, `workers` 1, no `flows`.
- Password: 8-64 characters with at least one lowercase letter, one uppercase letter, one digit and one special character; at least as strict as Activepieces' own sign-up rule, so a password devstack accepts never fails sign-up.
- `queue: true` needs `database: postgres` and `redis`; `workers` 1-8, only with queue. `flows` is activepieces-only.
- Connections: add-only, matched by name and piece, for the services listed in AC21 that are running.
- Flows: add-only, matched by display name, top-level `.json` files only, imported disabled.
- The encryption key and JWT secret are fixed devstack values.
- Mailpit email and the Activepieces settings are fixed when the container is created.

## Scope
- In scope: the `activepieces` catalog service in the AI Agents group; admin sign-up from credentials and the changed-login warning; proxy URLs and webhooks; the `database` choice (pglite, postgres); queue mode with `workers`; Mailpit email; add-only pre-created connections; add-only flow import; env keys; `config create` and `project compose` support; README section and devstack skill update; unit and integration tests.
- Out of scope: connections for redis, ollama, litellm or any service not in AC21; Activepieces AI-provider settings; updating an existing admin's login; creating API keys; custom or private pieces; offline piece bundles; exporting flows to the repo; updating, publishing or enabling imported flows; `devstack activepieces` subcommands; Activepieces enterprise or cloud features (SSO, multiple projects, git sync); Grafana/lgtm metrics; GPU.
- Must stay unchanged: all existing commands, flags, devstack.yaml keys and validation, defaults, env keys and checklist rows and their order; every n8n behaviour; `devstack list` output for existing services; `down` behaviour.
