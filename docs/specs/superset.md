# Superset service

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, go test (unit) and go test -tags integration (Docker)

## Problem
Projects that want to explore or chart their data locally have no BI tool in devstack, so developers run Apache Superset by hand and then wire it to the stack's databases themselves. A `superset` service that starts ready to log in, already connected to the project's postgres and mysql, removes that setup.

## User stories
- As a developer, I can run `devstack up superset` and open Superset at `http://superset.<project>.localhost`, logged in with known credentials.
- As a developer, Superset already lists the project's postgres and mysql (and their readers) as databases, so I can open SQL Lab or build a chart straight away.
- As a developer, I can keep Superset's dashboards and charts in the project's postgres instead of SQLite, the same way I can for keycloak, openfga and nocodb.
- As a developer, `devstack env` gives me the Superset URL and admin login for scripts and tests.

## Acceptance criteria
- AC1: `devstack list` shows a `superset` row with version 6.1.0, no host ports, proxy hostname `superset`, and a description.
- AC2: `devstack up superset` in a project folder starts Superset; `up` succeeds only when it is healthy, and `http://superset.<project>.localhost` shows the login page.
- AC3: Superset is served through the shared Traefik proxy at `http://superset.<project>.localhost`; no host port is published for it, and `up` starts the proxy when it is not running.
- AC4: With the proxy on another port (`~/.config/devstack/config.yaml` `proxy.port: 8080`), Superset answers at `http://superset.<project>.localhost:8080`, and its redirects and links (login redirect, logout, share and permalink URLs) use that hostname and port.
- AC5: Superset's redirects and links never point at the container's internal address or at `localhost:8088`, and logging in through the proxy keeps the session (no login loop).
- AC6: From a container on the stack network, `http://superset.<project>.localhost` (port 80) reaches Superset, the same as the other proxied services.
- AC7: A second project folder with the same name fails `up` naming the `superset` hostname and the other project, as for every other proxied service.
- AC8: Logging in with `admin` / `admin` succeeds on a fresh stack. With `credentials: {user: u, password: p}` under `superset` in `devstack.yaml`, on a fresh data volume, `u` / `p` succeeds and `admin` / `admin` fails.
- AC9: Without a `database` key, Superset's dashboards, charts and users survive `devstack down` and `devstack up`, and are gone after `devstack down --volumes` and `devstack up`.
- AC10: With `database: postgres` under `superset` and `up` run without names, the stack also runs `postgres` (added when not listed), a `superset` database exists on the postgres writer, and Superset's data survives `down` and `up`.
- AC11: `devstack up superset` (named on the command line) uses SQLite even when `devstack.yaml` sets `database: postgres`.
- AC12: `database` with a value other than `sqlite` or `postgres` under `superset` fails the command with a `devstack:` config error before anything starts.
- AC13: After `up` with `postgres` and `superset` in the stack, Superset lists a database connection named `postgres` that reaches the project's postgres database with the configured credentials, and a SQL Lab query `select 1` on it returns 1.
- AC14: After `up` with `mysql` and `superset` in the stack, Superset lists a connection named `mysql` that reaches the `devstack` database, and `select 1` on it returns 1.
- AC15: With `replica: true` on postgres or mysql, Superset also lists `postgres (reader)` or `mysql (reader)`, connected to the reader.
- AC16: Starting `superset` first and running `devstack up postgres` later adds the `postgres` connection during that later `up`.
- AC17: A connection the user has edited or one they added under any name is unchanged after another `up`; connections are never deleted by devstack, including when postgres or mysql is no longer in the stack.
- AC18: If a connection cannot be added, `up` exits with status 1 and a `devstack:` error naming the connection and the reason; the superset, postgres and mysql containers keep running.
- AC19: The first `up` of a given superset version prepares a local Superset image that includes the MySQL driver; later `up`s with that version, including from other projects, reuse it and start without network access.
- AC20: `devstack env` prints `SUPERSET_URL`, `SUPERSET_ADMIN` and `SUPERSET_ADMIN_PASSWORD` with the configured values.
- AC21: `devstack status` shows `superset` with its state and URL; the one-shot init container is not listed once it has succeeded.
- AC22: `devstack logs superset` shows the logs of the web app and of its one-shot init and database containers.
- AC23: `devstack config create` writes `superset:` with `database: postgres` when it was started that way, and with `version`/`credentials` only where they differ from the defaults.
- AC24: In the `up` checklist, checking `superset` shows a database choice row under it (SQLite or postgres), like nocodb.
- AC25: All existing services, ports, credentials, hostnames and `env` keys behave as before.

## Detailed behaviour

### list
One new row: `superset`, version 6.1.0, host ports none, proxy hostname `superset`, description "Apache Superset BI web app (SQL Lab, charts, dashboards)".

### up
- Superset serves its web UI and API only through the shared Traefik proxy at `http://superset.<project>.localhost` (with the proxy port when it is not 80), like every other web UI. No host port is published. `up` starts the proxy when needed, and the proxy joins the project network under that hostname so containers reach it too.
- Superset is configured to trust the proxy and to know its public URL (scheme, hostname and port), so its redirects, links, login and logout stay on the proxy hostname. Changing the proxy port takes effect for Superset's links after `devstack down` and `devstack up`, as for the other services that build URLs from the port.
- Before the web app starts, a one-shot `superset-init` container prepares Superset's metadata store (schema migrations, base roles and permissions) and creates the admin account from `user` and `password` if it does not exist. It exits when done. A failed init fails `up`, naming `superset` and suggesting `devstack logs superset`.
- The admin account is created only on first start of a data volume; later credential changes need `devstack down --volumes`, as for every other service.
- Superset's application secret key is a fixed devstack value, so connection passwords Superset stores stay readable across `down`/`up`.
- Health: `up` waits until Superset's health check answers. The first start runs migrations and can take a minute or more; the README tells users to pass a longer `--timeout` on slow machines.
- No example dashboards or datasets are loaded.
- Only the web app runs: no background workers, no cache server, no alerts, reports or thumbnails. SQL Lab queries run synchronously.
- Image: the first `up` that needs a given superset version builds a local image from the official `apache/superset:<version>` image plus the MySQL driver, and shows progress like an image pull. It is reused by every project and does not count toward `--timeout`. A failed build (for example, no network) fails `up` with a `devstack:` error naming `superset` and the reason, before any container starts.

### up: metadata store
- Default: SQLite in the `superset-data` volume, kept across `down`, removed by `down --volumes`.
- `database: postgres`: the same rules as keycloak, openfga and nocodb under "Service databases": `postgres` is added when not listed; a one-shot `superset-db` container creates the `superset` database on the writer if missing; applies only when `up` runs without names; the checklist offers it as a choice row under `superset`; changing it takes effect only after `down` and `up`, and data is not moved between stores.

### up: database connections
- After superset is healthy (and after any Ollama model pulls), each `up` that ends with superset running checks which of these the stack has, and adds those that Superset does not already have under that exact name:

  | Connection name | Points at |
  |---|---|
  | `postgres` | postgres writer, its configured `database`, `user`, `password` |
  | `postgres (reader)` | postgres reader (only with `replica: true`) |
  | `mysql` | mysql writer, `devstack` database, `root` and the configured `password` |
  | `mysql (reader)` | mysql reader (only with `replica: true`) |

- Connections point at the services' names on the stack network, not at host ports, so they work whatever host ports are configured.
- A connection that already exists under one of these names is left as it is, even if its settings differ. Connections are never edited or deleted by devstack.
- `up` prints one line per connection added. When nothing is added, it prints nothing about connections.
- If adding a connection fails, `up` stops with an error naming the connection and the reason (for example, Superset could not reach the database). Containers keep running; a later `up` retries.
- Other services (mongodb, elk, kafka, redis, floci) are not registered.
- With `database: postgres`, the `superset` metadata database is not registered as a connection; only the configured application database is.

### Connection details (up and status)
- URL: `http://superset.<project>.localhost`
- User and Password: the admin credentials.
- Metadata: `sqlite` or `postgres`.

### status
Same states as other services. The one-shot `superset-init` and `superset-db` containers are ignored once they succeed; a failed one shows `superset` as `unhealthy`.

### env
| Key | Value |
|---|---|
| `SUPERSET_URL` | `http://superset.<project>.localhost` (with the proxy port when not 80) |
| `SUPERSET_ADMIN` | admin user |
| `SUPERSET_ADMIN_PASSWORD` | admin password |

### logs
`devstack logs superset` shows the web app plus `superset-init` (and `superset-db` with postgres), each line prefixed with its container.

### config create
Writes `superset:` with `version`, `credentials` and `database` only where they differ from the defaults.

### Error states
- Unknown keys under `superset` (anything but `version`, `ports`, `credentials`, `database`) fail as config errors before anything starts.
- Empty `user` or `password` fail as config errors.
- Image build, init, health and connection failures each fail `up` with a `devstack:` message naming `superset`, exit status 1.

## Access and permissions
Local-only developer tool. Superset is reachable only through the proxy on loopback. The admin account is the only account created; the user manages any others in Superset itself. Connections are added with the database credentials from `devstack.yaml`, so anyone with Superset admin access can query those databases.

## Business rules
- Default version: 6.1.0 (latest stable at time of writing; 7.0 is still a release candidate). `version` picks another official tag.
- Default credentials: `user`=admin, `password`=admin. Both overridable, non-empty.
- `database`: `sqlite` (default) or `postgres`; accepted only by `keycloak`, `openfga`, `nocodb` and `superset`.
- The secret key is not a credential and cannot be overridden.
- Connection names are fixed as listed above.

## Scope
- In scope: the `superset` catalog service, serving it through the shared Traefik proxy, its local image, metadata store choice, automatic connections to postgres and mysql (and their readers), `list`, `up`, checklist, `status`, `env`, `logs`, `config create`, README updates.
- Out of scope: Celery workers, Redis caching, async SQL Lab, alerts and reports, thumbnails, example data, connections to non-SQL services, single sign-on with keycloak, running superset on `devstack swarm`, the Grafana LGTM stack (separate spec).
- Must stay unchanged: every existing service, its ports, credentials, hostnames, `env` keys and `database` behaviour; the shared proxy; `devstack swarm`.
