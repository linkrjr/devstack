# devstack

`devstack` starts the backing services a project needs (databases, queues, mail, AWS, GCP or Azure emulation, secrets, git hosting) in Docker, one stack per project folder, and prints how to connect to them. Web UIs and HTTP APIs are served by hostname, such as `http://kibana.myapp.localhost`, through one shared proxy.

## Requirements

- macOS
- Go 1.26.3 or newer (see `go.mod`), to install
- A Docker-compatible runtime: Docker Desktop, OrbStack or Colima
- For `devstack swarm` only: Lima 1.0 or newer (`brew install lima`)
- Docker Compose v2.21 or newer. Older versions fail in unclear ways, and devstack does not check the version. With Colima, install it with `brew install docker-compose`.

## Install

```sh
go install github.com/linkrjr/devstack/cmd/devstack@latest
```

From a checkout of the repository, run this from the repository root instead:

```sh
go install ./cmd/devstack
```

Either way this puts the `devstack` binary in `$(go env GOPATH)/bin`.

### Claude Code skill

`skills/devstack` is a Claude Code skill that teaches Claude to run devstack in any project: which commands to use, how to connect an app, and the pitfalls (the interactive checklist, `logs` following forever, `down --volumes` deleting data). Its reference file is a link to this README. To make it available in every project, link it into your Claude Code skills folder from the repository root:

```sh
ln -s "$PWD/skills/devstack" "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/skills/devstack"
```

Link from a checkout that stays put, so the skill follows the README as you pull.

### Set up a project with `/devstack-init`

`skills/devstack-init` is a Claude Code skill that reads a project for the backing services it needs (databases, queues, caches, cloud emulators) and proposes a devstack stack with the evidence for each service. It is invoked only with `/devstack-init`, never by Claude on its own. Nothing is written or started until you approve the proposal; after approval it writes `devstack.yaml`, the env file and `DEVSTACK.md`, starts the stack and wires the app to it. It reads the files of the `skills/devstack` skill, so link both, with the same `ln -s` command as above, changing the folder name:

```sh
ln -s "$PWD/skills/devstack-init" "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/skills/devstack-init"
```

The skill is described in [`skills/devstack-init/SKILL.md`](skills/devstack-init/SKILL.md). Its sample projects, answer keys and eval cases are described in [`skills/devstack-init/evals/README.md`](skills/devstack-init/evals/README.md).

## Commands

Run `devstack` from the project folder. Commands act only on that folder's stack.

Each command has a shortcut that runs the same command with the same arguments, for example `devstack u --timeout 5m postgres` instead of `devstack up --timeout 5m postgres`. Shortcuts work only as the first argument. Subcommand names have no shortcuts, so `ollama ls` still lists models and `ls` alone means `list`. Run `devstack` or `devstack help` for the help screen, and `devstack <command> -h` for one command's help.

| Shortcut | Command | What it does |
|---|---|---|
| `ls` | `devstack list` | Prints each catalog service with its default version, host ports, proxy hostnames and description. Does not need Docker. |
| `u` | `devstack up [--timeout 120s] [service...]` | Starts the named services, or the services in `devstack.yaml`, or the ones you pick in the checklist. Waits for health checks and prints connection details. |
| `d` | `devstack down [--volumes]` | Stops and removes the project's containers. Data is kept unless `--volumes` is given. Removes the shared proxy once no project needs it. |
| `s` | `devstack status` | Lists the project's services with their state (`running`, `starting`, `unhealthy`, `stopped`) and connection details. |
| `e` | `devstack env` | Prints `KEY=VALUE` lines for the project's services, for a `.env` file. |
| `l` | `devstack logs [service...]` | Follows the logs of the named services, or of all the project's services. Ctrl-C stops. |
| `c` | `devstack config create [--force]` | Writes `devstack.yaml` from the project's containers. See [Saving the running stack](#saving-the-running-stack). |
| `ol` | `devstack ollama ls` | Lists the models in the project's Ollama as a NAME / SIZE / MODIFIED table, or prints `no models`. |
| `ol` | `devstack ollama pull <model>...` | Downloads models into the project's Ollama. See [Ollama models](#ollama-models). |
| `pr` | `devstack project compose` | Prints a Compose file with one `app` service that joins the stack's network and reaches the running services. See below. |
| `sw` | `devstack swarm create\|start\|stop\|status\|delete` | Runs a local Docker Swarm in Lima VMs. Works from any folder. See [Docker Swarm on Lima](#docker-swarm-on-lima). |

Every error exits with status 1 and a `devstack:` message.

### Choosing services for `up`

1. Names on the command line win.
2. Otherwise, services listed in `devstack.yaml` in the current folder. The file is not searched for in parent folders.
3. Otherwise, an interactive checklist. Up and down arrows move, space toggles, enter confirms, and Esc or Ctrl-C cancels. Confirming with nothing checked starts nothing. The checklist needs a terminal on stdin.

   Checking `postgres` or `mysql` shows an indented `setup read-write replication` row right under it. The row is a cursor stop, and space ticks it. Checking `ollama` shows `use Ollama running on the host` (see [Ollama on the host](#ollama-on-the-host)). Checking `floci` shows `(x) AWS`, `( ) GCP` and `( ) Azure`, of which exactly one is picked (AWS at first, space picks another), and `[ ] run two regions` (see [Cloud emulator: floci](#cloud-emulator-floci)). Checking `keycloak`, `openfga`, `nocodb` or `superset` shows a choice between its own store (picked at first) and `( ) use the PostgreSQL database`; picking PostgreSQL also checks `postgres`, without replication, unless it is checked already or the project already runs it (see [Service databases](#service-databases)). Checking `litellm` shows the same database choice (`(x) no database` at first) and `[ ] cache responses in Redis`; ticking the cache row also checks `redis`, unless it is checked already or the project already runs it (see [LiteLLM](#litellm)). Checking `n8n` shows `(x) use the internal SQLite database` (at first) and `( ) use the PostgreSQL database`, of which exactly one is picked, and `[ ] queue mode with Redis workers`. Picking PostgreSQL checks `postgres`, as for the services above; ticking the queue row also picks PostgreSQL and checks `postgres` and `redis`, unless they are checked already or the project already runs them (see [n8n](#n8n)). Checking `activepieces` shows the same three rows, with `(x) use the embedded PGlite database` in place of SQLite, and they work the same way (see [Activepieces](#activepieces)). Unchecking the service hides the rows and clears the ticks. Ticked rows apply as soon as you confirm, with no further questions.

   `n8n` and `activepieces` are not in the flat list. They are under a collapsible `▸ AI Agents` row, after the other services. The row starts closed; right arrow or space opens it (`▾ AI Agents`, with `n8n` and then `activepieces` indented under it), and left arrow closes it. The row itself is never ticked. While it is closed it shows the number of ticked services inside, as `▸ AI Agents (1 selected)`, and up and down arrows skip the hidden rows.

If `devstack.yaml` exists but lists no services, `up` fails instead of showing the checklist.

Unknown service names fail before anything starts. The error lists the unknown names and the valid ones.

`up` runs in this order: check Docker, validate the config and names, check host ports and the proxy, check the host Ollama (if any), build local images, pull missing images, start the services, wait for health, attach the proxy, pull Ollama models, add Superset connections, add LiteLLM models, add n8n credentials, import n8n workflows, create the Activepieces admin, add Activepieces connections, import Activepieces flows, print connection details.

- A host port that is already in use, or that two services both want, fails `up` before anything starts. The error names the port, the service and the `devstack.yaml` key to change. The proxy port is checked too, unless the proxy already has it.
- `up` only reports success once every started service is healthy and every Ollama model is pulled. Image and model pulls do not count toward the timeout. `--timeout` (a Go duration such as `90s` or `5m`) limits the health wait and the host Ollama checks, and defaults to 120s.
- If a service is not healthy in time, `up` names it, and suggests `devstack logs <service>` and checking Docker's memory allocation. For a service with a read replica, it says whether the writer, the reader or both.
- Ctrl-C during `up` leaves started containers running and exits with an error. Run `devstack down` to stop them.
- Running `up` again adds the services you name and leaves running ones untouched.

## Project config: `devstack.yaml`

The file is optional. It lives in the project root and is read by `up`, `status` and `env`.

```yaml
services:
  postgres:
    version: "17"
    ports:
      postgres: 5433
    credentials:
      password: s3cret
  redis:
  elk:
    credentials:
      password: local-elk-pass
```

- `services` names catalog services. A service with no settings can be written as `redis:` with nothing after it.
- Each service accepts `version`, `ports` and `credentials`. Port and credential keys are the names in the table below. Quote versions so YAML reads them as text.
- `replica` is accepted only by `postgres` and `mysql`, `models` and `host` only by `ollama`, `cloud`, `multi_region` and `regions` only by `floci`, `database` only by `keycloak`, `openfga`, `nocodb`, `superset`, `litellm`, `n8n` and `activepieces`, `cache` and `model_list` only by `litellm`, `queue` and `workers` only by `n8n` and `activepieces`, `workflows` only by `n8n`, and `flows` only by `activepieces`. See [Read replicas](#read-replicas), [Ollama models](#ollama-models), [Ollama on the host](#ollama-on-the-host), [Cloud emulator: floci](#cloud-emulator-floci), [Service databases](#service-databases), [LiteLLM](#litellm), [n8n](#n8n) and [Activepieces](#activepieces).
- Unknown keys, bad YAML, more than one YAML document, unknown services, unknown port or credential names, empty values, and out-of-range ports (1-65535) fail the command before anything starts.
- `elk`: the `user` credential cannot be overridden. The `password` must be at least 6 characters and contain no whitespace.
- `forgejo`: the `password` must be at least 8 characters.
- `mysql`: the `user` credential is always `root` and cannot be overridden.
- `nocodb`: the `password` must be at least 8 characters.
- `litellm`: the `master_key` must start with `sk-`.
- `n8n`: the `email` must be an email address, and the `password` must be 8 to 64 characters with a digit and an uppercase letter. `database` must be `sqlite` or `postgres`, `workers` a whole number from 1 to 8, and `workflows` an existing folder. See [n8n](#n8n).
- `activepieces`: the `email` must be an email address, and the `password` must be 8 to 64 characters with a lowercase letter, an uppercase letter, a digit and a special character. `database` must be `pglite` or `postgres`, `queue: true` needs `database: postgres`, `workers` is a whole number from 1 to 8 and needs `queue: true`, and `flows` is an existing folder. See [Activepieces](#activepieces).

### Saving the running stack

`devstack config create` writes `./devstack.yaml` from the services that have a container now (running, starting or unhealthy; stopped ones are left out), so a later `devstack down` and `devstack up` recreate the same stack. It prints the path and the services it included.

- `version`, `ports` and `credentials` are listed only where they differ from the catalog defaults. A service that uses only defaults is written as `name:`.
- `replica: true` is set for a service that runs a reader.
- `database` is set for `keycloak`, `openfga`, `nocodb`, `superset`, `n8n` and `activepieces` when they were started with a database other than their own, and for `litellm` when it runs with `postgres`.
- `n8n` and `activepieces` get `queue: true` when they run in queue mode and `workers` only when it is not 1. `n8n` gets `workflows` when it imports from a folder, and `activepieces` gets `flows`.
- `cache: true` is set for `litellm` when it caches its responses. `model_list` is written as the existing `devstack.yaml` has it, with the entries' `name`, `model`, `api_key_env` and `api_base`; a key value is never written.
- `floci` gets the `cloud`, `regions` and `multi_region` it was started with, each only where it differs from the default.
- `models` lists the models the project's Ollama has now. While the `ollama` container is still starting or unhealthy it cannot be asked, so `models` stays as the existing `devstack.yaml` (or the default) has it. A config cannot express an empty list, so an Ollama with no models gets no `models` key, and a later `up` pulls the default model.
- `host: true` is set for `ollama` when the existing `devstack.yaml` already sets it, there is no `ollama` container, and the host Ollama answers on the `api` port. Its `models` come from the host Ollama. A host Ollama that does not answer is left out of the file.
- The settings are the ones recorded on the containers when `up` created them, as plain JSON in the `devstack.settings` label of every container, credentials included, except the owner password of n8n and the admin password of activepieces (see below).
- n8n's owner password is never recorded, because n8n is given only its bcrypt hash and the plain password must not appear in a container's labels. Activepieces' admin password is never recorded either: the container is not given it, devstack uses it only to sign up the admin. So when one of them was overridden, `config create` cannot write it. It still writes the file and exits 0, and prints a note asking you to add `services.n8n.credentials.password` or `services.activepieces.credentials.password` to `devstack.yaml` by hand. A password that an existing `devstack.yaml` already has is kept, with no note. Anything that shows container labels (`docker ps --format '{{.Labels}}'`, Portainer, cAdvisor) shows them. The generated `devstack.yaml` holds any non-default password in plain text, so do not commit it blindly. Containers created by an older devstack record none: for those, the overrides in the existing `devstack.yaml` are used.
- It fails if `devstack.yaml` exists, unless you pass `--force` (which also replaces a file that fails validation), and it fails without writing a file if no service has a container. It only looks at the current folder.

### Changing config

Editing `devstack.yaml` does not change containers that are already running, and `up` does not recreate them. After changing ports, version or credentials, run `devstack down` and then `devstack up`.

Credential overrides take effect only when a service's data volume is first created. For a service that already has data, run `devstack down --volumes` and then `devstack up`, or the old credentials stay in the volume. The exception is n8n's owner `email` and `password`, which n8n takes from `devstack.yaml` on every start (see [n8n](#n8n)). Activepieces' admin `email` and `password` are the other way round: the admin is created once, so a change applies only to a new data volume (see [Activepieces](#activepieces)). `floci` credentials are only printed for your app to use; the emulators do not check their secrets (see [access control](#cloud-emulator-floci) for what they do check).

## Services

Default host ports are published on `127.0.0.1` only. HTTP ports publish no host port: the [proxy](#proxy-hostnames) serves them at `http://<name>.<project>.localhost`, where `<project>` is the project folder's name.

| Service | Version | Host ports (name: default) | Proxy hostnames | Default credentials | Data kept across `down` |
|---|---|---|---|---|---|
| `floci` | AWS 2.4.0, GCP 0.12.0, Azure 0.16.0; console floci-ui 0.9.0; AWS dashboard floci-dash 0.5.0 | none | `floci`, or `<region>.floci` per region; `floci-ui`; `floci-dash` (AWS only) | depends on the cloud, see [floci](#cloud-emulator-floci) | yes |
| `postgres` | 18 | postgres: 5432, reader: 5433 (with `replica` only) | none | `user`=postgres, `password`=postgres, `database`=postgres | yes |
| `mysql` | 8.4 | mysql: 3306, reader: 3307 (with `replica` only) | none | `user`=root (fixed), `password`=mysql, `database`=devstack | yes |
| `mongodb` | 8 | mongodb: 27017 | none | `user`=root, `password`=mongo | yes |
| `redis` | 8 | redis: 6379 | none | none | yes |
| `rabbitmq` | 4 (`-management` image) | amqp: 5672 | `rabbitmq` (web UI) | `user`=guest, `password`=guest | yes |
| `mailpit` | v1 | smtp: 1025 | `mailpit` (web UI) | none | yes |
| `elk` | 8.19.23 | logstash: 5044 | `elasticsearch`, `kibana` | `user`=elastic (fixed), `password`=changeme | yes |
| `vault` | 1.21 | none | `vault` | `token`=root | no |
| `kafka` | 4.2.2 | broker: 9092 | none | none | yes |
| `forgejo` | 17 | ssh: 2222 | `forgejo` | `user`=devstack, `password`=devstack-admin | yes |
| `ollama` | 0.40.13 | api: 11434 (with `host` only) | `ollama` | none | yes |
| `keycloak` | 26.8 | none | `keycloak` | `user`=admin, `password`=admin | yes (H2 or postgres) |
| `openfga` | v1.22 | none | `openfga` (HTTP), `openfga-grpc` (gRPC) | none | yes (SQLite or postgres) |
| `nocodb` | 2026.10.1 | none | `nocodb` | `email`=admin@example.com, `password`=Devstack-admin1 | yes (SQLite or postgres) |
| `superset` | 6.1.0 | none | `superset` | `user`=admin, `password`=admin | yes (SQLite or postgres) |
| `lgtm` | 0.41.0 | otlp_grpc: 4317, otlp_http: 4318 | `grafana` | `user`=admin, `password`=admin | yes (traces from the last minute or two before `down` can be lost) |
| `litellm` | v1.113.4 | none | `litellm` | `master_key`=sk-devstack, `user`=admin, `password`=admin (admin UI, with `postgres` only) | no by default (no database); yes with `database: postgres` |
| `n8n` | 3.7.6 | none | `n8n` | `email`=admin@example.com, `password`=Devstack-admin1 (owner login) | yes (SQLite or postgres) |
| `activepieces` | 0.95.0 | none | `activepieces` | `email`=admin@example.com, `password`=Devstack-admin1 (admin login) | yes (PGlite or postgres) |

- `elk` runs Elasticsearch, Logstash and Kibana as one service. Logstash receives beats on 5044 and sends every event to Elasticsearch (as `elastic`, into the default data stream, for example `logs-generic-default`, which a Kibana data view can find) and to stdout, shown by `devstack logs elk`. A stack started by an older devstack needs `devstack down` and `devstack up` to get the new pipeline.
- `vault` runs in dev mode with no data volume, so its secrets are lost on `down`.
- `kafka` is a single KRaft node advertised at `localhost:9092` to the host. Containers on the stack network reach it at `kafka:19092`.
- Every container devstack starts maps `host.docker.internal` to the host. A stack started by an older devstack needs `devstack down` and `devstack up` to get the `kafka:19092` listener and this mapping, because `up` does not recreate running containers.
- `forgejo` creates its admin account from `user` and `password`, serves its web UI and git over HTTP at `http://forgejo.<project>.localhost`, and serves git over SSH on host port 2222.
- `mongodb` is a single node with no replica set.
- `ollama` runs on the CPU only. Its models are described in [Ollama models](#ollama-models).
- `keycloak` runs in dev mode (`start-dev`) and creates its admin account in the `master` realm from `user` and `password` on its first start. Tokens name `http://keycloak.<project>.localhost` as issuer, also for containers that reach it through the proxy. `env` prints `KEYCLOAK_URL`, `KEYCLOAK_ADMIN` and `KEYCLOAK_ADMIN_PASSWORD`.
- `openfga` has no authentication and no playground. `env` prints `FGA_API_URL` and `FGA_GRPC_ADDR`. Its schema migrations run in a one-shot `openfga-migrate` container before it starts, for SQLite and postgres alike.
- `nocodb` creates its super admin from `email` and `password` on its first start. `env` prints `NOCODB_URL`. Its first start with SQLite takes about a minute and a half while it creates its tables; pass a longer `--timeout` on slow machines.
- `superset` is served only through the proxy, at `http://superset.<project>.localhost`. A one-shot `superset-init` container migrates its metadata database, syncs its roles and creates the admin from `user` and `password` (only when it does not exist yet) before the web app starts. Its secret key is a fixed devstack value and cannot be changed. The first start may take a minute; pass a longer `--timeout` on slow machines. It is the web app only: no example data, Celery, Redis or alerts. `env` prints `SUPERSET_URL`, `SUPERSET_ADMIN` and `SUPERSET_ADMIN_PASSWORD`. See [Superset connections](#superset-connections).
- `lgtm` runs Grafana's all-in-one `grafana/otel-lgtm` image as one container: Grafana, Loki (logs), Tempo (traces), Prometheus (metrics) and an OpenTelemetry collector. Grafana is served only through the proxy, at `http://grafana.<project>.localhost` (plus the proxy port when it is not 80), with no host port. Its root URL is that address, so its redirects and links stay on it. Log in with `user` and `password`; anonymous access is off. Those credentials apply only when the `lgtm-data` volume is first created, so after changing them run `devstack down --volumes` and `devstack up`. The Loki, Tempo and Prometheus data sources are provisioned. `up` waits until Grafana and both OTLP receivers answer.
  - Apps send OTLP to `127.0.0.1:4317` (gRPC) and `127.0.0.1:4318` (HTTP), or from a container on the stack network to `lgtm:4317` and `lgtm:4318`. The `otlp_grpc` and `otlp_http` port keys move the host ports. These ports are not proxied.
  - Only telemetry your apps send over OTLP, and the traces of [LiteLLM](#litellm), is collected. Logs, metrics and state of the other stack services are not.
  - `env` prints `GRAFANA_URL`, `GRAFANA_ADMIN`, `GRAFANA_ADMIN_PASSWORD`, `OTEL_EXPORTER_OTLP_ENDPOINT` (`http://localhost:<otlp_http>`) and `OTEL_EXPORTER_OTLP_PROTOCOL` (`http/protobuf`).
  - Telemetry, dashboards and Grafana users live in the `lgtm-data` volume: they survive `down` and are removed by `down --volumes`. Traces sent within roughly the last minute or two before `devstack down` can be lost, because Tempo does not flush recent traces when it stops. Logs, metrics, dashboards and users survive.
- `litellm` runs the LiteLLM AI gateway as one OpenAI-compatible API for Ollama and cloud models. It has its own section, [LiteLLM](#litellm).
- `n8n` runs the n8n workflow automation editor as one container. It has its own section, [n8n](#n8n).
- `activepieces` runs the Activepieces workflow automation builder as one container. It has its own section, [Activepieces](#activepieces).

### Local images

Some services run from an image devstack builds on your machine. For now that is `superset`: the first `up` of a version builds `devstack/superset:<version>` from `apache/superset:<version>`, adding the `pymysql` and `psycopg2-binary` drivers the official image lacks. The build needs network access once. Every project reuses the image, so later `up`s need no network for it. The build does not count toward `--timeout`. If it fails, `up` fails with the service and image name before anything starts.

### Superset connections

Each `up` that ends with `superset` running adds the connections it lacks to the SQL services running in the project, whether or not that `up` started them: `postgres`, `postgres (reader)`, `mysql` and `mysql (reader)`. The readers are added only with `replica`. Connections use the services' stack-network names and ports and their configured credentials and database, with `postgresql+psycopg2://` and `mysql+pymysql://` URLs.

- `up` prints one line per connection it adds, such as `superset: added connection "postgres"`, and nothing when it adds none.
- Existing connections are never edited or deleted, including when `postgres` or `mysql` is no longer in the stack. Connections you add under other names stay as they are.
- A connection is matched by its exact name. If you rename one, the next `up` adds it again.
- Connections you add to MySQL by hand must use `mysql+pymysql://`.
- If a connection cannot be added, `up` exits with status 1 and names the connection and the reason. The containers keep running, and a later `up` tries again.
- Superset's own metadata database is not added.
- A `superset` started by an older devstack needs `devstack down` and `devstack up` to get the image and settings this needs.

## Proxy hostnames

A Compose project shared by every devstack project, `devstack-shared`, holds one Traefik container, `devstack-proxy`, and the Homepage dashboard, `devstack-home`. Traefik serves the HTTP ports of every project's services by hostname on host port 80, on `127.0.0.1` and `::1`. `*.localhost` names resolve to the loopback address on macOS, so no `/etc/hosts` entries are needed.

- Hostnames are `<name>.<project>.localhost`, where `<project>` is the project folder's name, lowercased, with anything but letters, digits and dashes turned into dashes. For example `http://mailpit.myapp.localhost` or `http://us-east-1.floci.myapp.localhost`. Any name under a hostname goes to the same service too, so S3 virtual-hosted URLs such as `http://mybucket.floci.myapp.localhost` work.
- Two project folders with the same name would share hostnames, so `up` in the second one fails, naming the hostname and the other project, until the first one runs `devstack down` or one folder is renamed.
- The shared project runs while any devstack project has containers, running or not, with or without hostnames: `devstack up postgres` starts it too. `down` removes it once no project has containers left, and leaves it running while another project still does. The proxy reads routes from container labels through the Docker socket (read-only), and only for containers devstack started. A new route can take a couple of seconds to answer.
- Because every `up` starts the shared project, every `up` checks that the proxy port is free, including stacks with no hostnames.
- A `devstack-proxy` Compose project, as older devstacks ran the proxy in, is removed by the next `up` or `down` in any project, and `devstack-shared` starts in its place. Nothing to do by hand. Hostnames of other projects are interrupted for a moment, as when the proxy port changes. If the removal fails, the error names `docker compose -p devstack-proxy down`.
- The proxy also joins each project's network under that project's hostnames, so containers on the network (such as the `app` from `devstack project compose`) reach the same URLs on port 80. Wildcard names (`mybucket.floci.myapp.localhost`) do not resolve inside containers, and some clients (curl, for one) send every `*.localhost` name to their own loopback. Use the container name and port there instead, for example `http://mailpit:8025`.
- The Traefik dashboard is at `http://traefik.localhost`.
- The devstack dashboard, [Homepage](https://gethomepage.dev), is at `http://home.localhost` (with the proxy port when it is not 80). `up` and `status` print its URL after the connection details. It shows one group per project, named after the project's hostname label (the `<project>` in `<name>.<project>.localhost`), with one entry per long-running container: the service name (the container's name when a service has several, such as `elasticsearch`, `kibana` and `logstash` for `elk`), its description, an icon and the container's state. An entry with a hostname links to the first one (`openfga` links to its HTTP API). An entry without one has no link, and its description ends with its host ports, for example `127.0.0.1:5432`. Entries show no credentials and no service widgets. A service appears a few seconds after `up` and goes away after `down`. Containers created by an older devstack have no dashboard labels and appear after `devstack down` and `devstack up`.
- The dashboard's config is written to `~/.config/devstack/homepage/` and rewritten on every `up` and `down`, so do not edit it. Homepage sees only devstack's containers, through a read-only filter container (`devstack-home-filter`) in the shared project: Homepage itself has no way to ignore other tools' `homepage.*` labels.
- To use another port, create `~/.config/devstack/config.yaml`:

  ```yaml
  proxy:
    port: 8080
  ```

  URLs then carry the port, for example `http://mailpit.myapp.localhost:8080`. The next `up` in any project recreates the proxy on the new port, which briefly interrupts every project's hostnames. Containers that build URLs from the port when created (floci's response URLs, forgejo's clone URLs) keep the old one until `devstack down` and `devstack up`. Inside containers the hostnames are always on port 80.
- A port in use by something else fails `up`, naming the port and this file. Unknown keys, bad YAML and out-of-range ports fail every command that reads it.

## Cloud emulator: floci

`floci` runs a local emulator of AWS, GCP or Azure ([floci](https://floci.io)). Pick the cloud, and whether to run two separate regions, in `devstack.yaml`:

```yaml
services:
  floci:
    cloud: gcp            # aws (default), gcp or azure
    multi_region: true    # default false: one region only
    regions: [us-central1, europe-west1]
```

- `regions` lists exactly two different regions, the first and the second, made of lowercase letters, digits and dashes. The defaults are `us-east-1` and `eu-west-1` (AWS), `us-central1` and `europe-west1` (GCP), and `eastus` and `westeurope` (Azure).
- Without `multi_region`, one emulator runs for the first region at `http://floci.<project>.localhost`. With `multi_region: true`, each region runs its own emulator, with its own data, at `http://<region>.floci.<project>.localhost`. The two never see each other's resources.
- Like `replica`, `multi_region` applies only when `up` runs without names: `devstack up floci` runs one region. `cloud` and `regions` apply either way. In the checklist, the cloud and `run two regions` are rows under `floci`, and use the default regions.
- Each emulator mounts the Docker socket, so services that start containers of their own (Lambda, Cloud Run, Azure Functions) work. The containers it starts are named after the project and region so the two regions do not collide.
- Data is kept per cloud and region, in the volume `floci-<cloud>-<region>-data`. The single emulator uses the first region's volume, so turning `multi_region` on keeps it. Changing `cloud`, `regions` or `multi_region` takes effect after `devstack down` and `devstack up`.
- Azure's Event Hubs, Service Bus and Kafka endpoints are not HTTP and are not published. Containers on the stack network can reach them at `floci:<port>` or `floci-<region>:<port>`.
- `floci-ui` ([floci-ui](https://github.com/floci-io/floci-ui)), floci's own web console, runs next to the emulator for every cloud at `http://floci-ui.<project>.localhost`. It serves only the chosen cloud, from the first region, and uses the project's credentials (for AWS the account root, so IAM enforcement does not limit it).
- With AWS, `floci-dash` ([floci-dash](https://github.com/ofsazib/floci-dash)) runs next to the emulator: an AWS console-style web UI at `http://floci-dash.<project>.localhost`, for browsing and managing resources. It uses the AWS credentials, which are the account root, so IAM enforcement does not limit it. With two regions it shows the first. To see the second, set the Floci URL in its Settings to `http://floci-<region>:4566`. It mounts the Docker socket for its EC2 web terminal. GCP and Azure have no dashboard.
- AWS path-style S3 requests to the hostname itself reach floci as plain `localhost`, because floci would otherwise read the hostname as a bucket name. Bucket names under the hostname (virtual-hosted style) keep their name.
- Each emulator enforces access control. The default credentials stay all-powerful, so apps that use them see no difference. Only identities you create are restricted:
  - AWS: IAM identity policies, role trust policies (`sts:AssumeRole`), permission boundaries, session policies, and service control policies attached through Organizations. The `access_key_id` credential (`test`) is the account root and is always allowed. Use the access key of an IAM user you created, or credentials from `AssumeRole`, to be checked. S3 bucket policies and ACLs are not checked, because floci's S3 check also verifies request signatures, which the proxy's `localhost` rewrite breaks.
  - GCP: IAM allow policies and custom roles on Pub/Sub, Secret Manager, Cloud Storage, Cloud Run services, Cloud Scheduler, Resource Manager and IAM. Only requests that carry a floci-issued token (for example from `generateAccessToken` for a service account) are checked. Anonymous requests, the default for the emulator env vars, are always allowed.
  - Azure: Azure Policy `deny`, `append` and `audit` rules on resource writes. floci-az stores RBAC role assignments but does not enforce them, and it accepts any storage credentials.

`env` prints the standard variables for the cloud, pointing at the first region, and with `multi_region` a `FLOCI_ENDPOINT_<REGION>` line per region (for example `FLOCI_ENDPOINT_EU_WEST_1`):

| Cloud | Credentials (overridable) | `env` keys |
|---|---|---|
| AWS | `access_key_id`=test, `secret_access_key`=test | `AWS_ENDPOINT_URL`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_DEFAULT_REGION` |
| GCP | `project_id`=floci-local | `PUBSUB_EMULATOR_HOST`, `FIRESTORE_EMULATOR_HOST`, `DATASTORE_EMULATOR_HOST`, `SECRET_MANAGER_EMULATOR_HOST` (all `host:port`), `STORAGE_EMULATOR_HOST` (a URL), `GOOGLE_CLOUD_PROJECT`, `GOOGLE_CLOUD_REGION` |
| Azure | `account_name`=devstoreaccount1, `account_key`=the well-known development key | `AZURE_STORAGE_CONNECTION_STRING`, `AZURE_BLOB_ENDPOINT`, `AZURE_QUEUE_ENDPOINT`, `AZURE_TABLE_ENDPOINT`, `AZURE_LOCATION` |

To reach the second region, point a client at its endpoint and name its region, for example with boto3: `boto3.client("sqs", region_name="eu-west-1", endpoint_url=os.environ["FLOCI_ENDPOINT_EU_WEST_1"])`.

`floci-aws` was renamed to `floci`. A `devstack.yaml` that still lists `floci-aws` fails as an unknown service, and the old `region` credential is now the first entry of `regions`. Data is not carried over: the new emulator starts with an empty `floci-aws-<region>-data` volume, and the old `floci-aws-data` volume stays until `devstack down --volumes`. Run `devstack down` before upgrading so the old `floci-aws` container goes too.

## Read replicas

`postgres` and `mysql` can run a writer and a read-only reader that streams from it. Turn it on per service in `devstack.yaml`:

```yaml
services:
  postgres:
    replica: true
  mysql:
    replica: true
```

- Only the config file turns replication on. Names on the command line always run a single node, and the checklist offers it as a sub-option (see Choosing services for `up`).
- The writer uses the service's usual port (postgres 5432, mysql 3306). The reader uses the `reader` port key (postgres 5433, mysql 3307), which can be overridden like any other port. Port checks cover it only when replicating.
- `up` waits for both containers. `up` and `status` print a Writer URL and a Reader URL, and `status` shows the worse state of the two. `env` adds `DATABASE_READER_URL` (postgres) or `MYSQL_READER_URL` (mysql). `devstack logs postgres` and `devstack logs mysql` show both containers.
- Turning `replica` on or off for a running stack takes effect only after `devstack down` and `devstack up`. Turning it off and back on may also need `devstack down --volumes`, because the reader's data can be stale.

### mysql replica details

- On the reader's first start it copies the writer's user databases. The `mysql` system schema is not copied, so accounts created by hand on the writer before replication was turned on are missing on the reader. Changing one of them later (for example with `ALTER USER`) stops replication, and `status` shows the reader unhealthy. Accounts created after replication started replicate normally. Fix it by removing the reader's volume or running `devstack down --volumes`.
- Until the copy finishes on that first start, the reader accepts writes. It is made read-only after the copy. The copy takes about 3 seconds for 128 MB and longer for more data. `up` is not healthy until the reader is read-only with both replication threads running. Later starts are read-only from the first connection.
- A database whose name contains a single quote or a backslash makes the copy fail. The reader never becomes healthy, and `up` fails with `mysql (reader): not healthy within <timeout>`. Rename or drop that database on the writer, then run `devstack down` and `devstack up`.
- A failed copy is retried every second. Each failure is written to the reader's output, so `devstack logs mysql` shows why. `up` itself reports only the timeout.
- Turning replication off keeps the writer's data, and the reader's volume stays until `devstack down --volumes`. Turning it on again after running a single node needs the reader's stale volume removed first: `docker volume rm <project>_mysql-reader-data` (the project name is `devstack-<folder>-<hash>`, as `docker volume ls` shows it). Otherwise the reader is healthy but misses writes made while replication was off. `devstack down --volumes` also works, but deletes all the project's data.
- Removing only the writer's volume while keeping the reader's leaves them out of sync. Use `devstack down --volumes`.

## Service databases

`keycloak`, `openfga`, `nocodb`, `superset`, `n8n` and `activepieces` keep their data in their own store by default: H2 (in the `keycloak-data` volume) for `keycloak`, PGlite (in the `activepieces-data` volume) for `activepieces`, and SQLite (in the `openfga-data`, `nocodb-data`, `superset-data` and `n8n-data` volumes) for the others. The `database` key keeps it in the project's `postgres` instead:

```yaml
services:
  keycloak:
    database: postgres   # or h2
  openfga:
    database: postgres   # or sqlite
  nocodb:
    database: postgres   # or sqlite
  superset:
    database: postgres   # or sqlite
  n8n:
    database: postgres   # or sqlite
  activepieces:
    database: postgres   # or pglite
  litellm:
    database: postgres   # or none
```

- `postgres` is added to the stack when it is not listed. Added this way it runs a single node with the defaults, or, when the project already runs it, as it was started (with its reader if it replicates). A `postgres` you list yourself runs as you configure it.
- Each service gets its own database (`keycloak`, `openfga`, `nocodb`, `superset`, `n8n`, `activepieces`) on the writer, owned by the postgres `user`. A one-shot `<service>-db` container creates it if missing before the service starts, and then `openfga-migrate` or `superset-init` runs its migrations. n8n and Activepieces run their own migrations in their main container, so they have no migration container. They exit when done; `status` ignores them once they succeed, and `devstack logs <service>` includes them.
- Like `replica`, `database` applies only when `up` runs without names: `devstack up keycloak` uses H2. The checklist offers it as a choice under each service.
- Changing `database` for a running service takes effect only after `devstack down` and `devstack up`. Data is not moved between stores.
- `status` and `env` show the database a running service was started with, read from its containers' recorded settings, even when `devstack.yaml` says otherwise.
- Changing the postgres credentials after the service's database was created needs `devstack down --volumes`, as for any credential change.
- `litellm` is the exception to the default: it keeps no data unless `database: postgres` (`none` is its default), which puts its models and keys in its own `litellm` database. See [LiteLLM](#litellm).

## Ollama models

`ollama` pulls the models listed under `models` in `devstack.yaml`. The default is `[llama3.2]`.

```yaml
services:
  ollama:
    models: [llama3.2, all-minilm]
```

- The list must not be empty. Each name must not be empty or start with `-`. A name listed twice is pulled once.
- `up` pulls the models after the server is healthy, in list order. A model already downloaded prints `ready` and is not pulled again. Any other model prints `pulling`, then `pulled` with the time it took. In a terminal, Ollama's own live progress is shown too.
- Pull time does not count toward `--timeout`. The first `up` needs network access to Ollama's model registry.
- If a pull fails, `up` fails with the model name and Ollama's last message. The `ollama` container keeps running, and models already pulled stay. Later models are not tried. Fix the name and run `devstack up` again.
- Ctrl-C during a pull stops `up`, but the download keeps running inside the container. The next `up` finishes it.
- Models are kept in the `ollama-data` volume. They survive `devstack down` and are deleted only by `devstack down --volumes`. Removing a name from `models` does not delete the model.
- `up` and `status` print an API URL and the model list. `env` prints `OLLAMA_HOST`.
- When [LiteLLM](#litellm) runs with `database: postgres`, models that `up` or `ollama pull` add to Ollama are also added to LiteLLM.

### Listing and pulling models

- `devstack ollama ls` prints the models in the project's Ollama as a table with NAME, SIZE and MODIFIED columns. With none it prints `no models` and exits 0.
- `devstack ollama pull <model>...` downloads each named model with the same `ready`, `pulling` and `pulled` output as `up`, and the same name rules as `models`. A name given twice is pulled once, in order. The first failure stops the command and names the model and Ollama's message.
- `pull` restarts no container and never edits `devstack.yaml`: add the model to `models` too if `up` should keep it. Ctrl-C stops the command, and the download keeps running inside Ollama.
- The project's Ollama is its running `ollama` container, reached through the proxy, or, when there is none and `devstack.yaml` has `host: true`, the host Ollama on the `api` port. A running container wins. Both commands fail, suggesting `devstack up ollama`, when neither is reachable.

## Ollama on the host

To use the Ollama already running on your machine instead of a container, set `host: true`:

```yaml
services:
  ollama:
    host: true
    models: [llama3.2]
```

- `up` starts no `ollama` container and does not port-check the API port. `ports: api:` is the port the host Ollama listens on (default 11434); a container Ollama ignores it and is served by the proxy at `http://ollama.<project>.localhost`. `host` on any other service fails with a config error. Like `replica`, `host` applies only when `up` runs without names: `devstack up ollama` starts a container. A running `ollama` container wins over `host: true` in `status` and `env`, and `up` with `host: true` fails until you run `devstack down` to remove it.
- Devstack never starts or stops the host Ollama. `down` and `down --volumes` leave it alone.
- Ticking `use Ollama running on the host` in the checklist is not saved anywhere. `status`, `env`, `ollama ls`, `ollama pull`, `config create` and `project compose` read `host: true` from `devstack.yaml` only, so they do not see a host Ollama chosen that way. Add `host: true` to `devstack.yaml` to make them see it.
- Before anything is pulled, `up` checks that the host API answers on the `api` port, then that a short-lived container (`busybox`, with `host.docker.internal` mapped to the host gateway) can reach `http://host.docker.internal:<port>`. Both checks must pass within `--timeout`. If the first fails, start Ollama on the host. If the second fails, set `OLLAMA_HOST=0.0.0.0` for the host Ollama and restart it, because by default it only listens on localhost.
- `up` then pulls the missing `models` into the host Ollama through its HTTP API, with the same `ready`, `pulling` and `pulled` lines and failure rules as in a container. Models stay in the host Ollama after a failure.
- `up` and `status` print the API URL for the host (`http://localhost:<port>`), the URL for containers (`http://host.docker.internal:<port>`) and the model list. `status` shows `ollama (running, host)` when the host answers and `ollama (unreachable, host)` when it does not. `env` prints `OLLAMA_HOST=http://localhost:<port>`.

## LiteLLM

`litellm` runs the [LiteLLM](https://docs.litellm.ai) proxy (image `ghcr.io/berriai/litellm:v1.113.4`) as one OpenAI-compatible API in front of the Ollama models of the stack and of cloud models. It is served only through the proxy, at `http://litellm.<project>.localhost` (plus the proxy port when it is not 80), with no host port. `up` waits until LiteLLM's health endpoint answers.

```yaml
services:
  litellm:
    database: postgres        # none (default) or postgres
    cache: true               # default false: cache responses in redis
    model_list:
      - name: gpt-4o-mini
        model: openai/gpt-4o-mini
        api_key_env: OPENAI_API_KEY
      - name: local-chat
        model: openai/local-chat
        api_base: https://llm.example.com/v1
```

- `credentials`: `master_key` (default `sk-devstack`) is the key every request must send, and `user` and `password` (both `admin`) log in to the admin UI. The `master_key` must start with `sk-`. Requests without it are rejected; with `Authorization: Bearer <master_key>` they are accepted.
- `database`, `cache` and `model_list` are the keys described below. Only `litellm` accepts `cache` and `model_list`.
- `devstack env` prints `LITELLM_URL` (the API URL), `OPENAI_BASE_URL` (the same URL with `/v1`) and `OPENAI_API_KEY` (the master key). `devstack project compose` prints the same three keys with the proxy hostname on port 80, so an `app` container can list the models with them.
- `up` and `status` print the API URL, the OpenAI base URL, the master key and the model names routed, or `none`. With `database: postgres` they also print the admin UI URL (`<url>/ui`) with `user` and `password`. With `cache: true` they say responses are cached in Redis, and with lgtm in the stack they say traces are sent to lgtm.

### Ollama routing

LiteLLM is configured when its container is created, and it routes to Ollama only when Ollama is in the stack at that time: Ollama is among the services `up` starts, or the project's Ollama is already running (as a container or on the host with `host: true`).

- Every `ollama/<model>` is routed to that Ollama, through a wildcard, so a model pulled after LiteLLM started (for example with `devstack ollama pull`) answers without restarting LiteLLM.
- Each name in Ollama's `models` is also routed under its bare name, such as `llama3.2`.
- A container Ollama is reached at its stack-network name and port (`http://ollama:11434`). A host Ollama is reached at `http://host.docker.internal:<api port>`.
- If Ollama joins the stack after LiteLLM was created, LiteLLM has no Ollama routes until it is recreated with `devstack down` and `devstack up`. In postgres mode the model sync below adds the bare names, but not the wildcard.
- A LiteLLM with no Ollama and no `model_list` entries starts and becomes healthy. `up` then prints one note that LiteLLM has no models, and names both ways to add them: `ollama` in the stack, or `model_list` in `devstack.yaml`.

### Cloud models: `model_list`

Each entry routes `name` to `model`, through `api_base` when it is given. An entry takes these keys, and no others:

- `name` and `model` (both required, not empty). `name` must not start with `ollama/`, must be unique in the list, and must not equal a model in Ollama's `models` when Ollama is in the stack.
- `api_key_env` (optional): the name of an environment variable. It must be letters, digits and underscores, not starting with a digit. LiteLLM gets that variable's value from the environment `devstack up` runs in.
- `api_base` (optional): an `http://` or `https://` URL.

The key value never appears in `devstack.yaml`, in the `devstack.settings` label, or in the output of `up`, `status` or `env`. It does reach the LiteLLM container as an environment variable named `DEVSTACK_KEY_<VARIABLE>`, so `docker inspect` shows it. When `up` creates the LiteLLM container and the variable is unset or empty, `up` fails before anything starts, naming the variable and the entry. A running LiteLLM is left alone, so `up` does not check it.

An empty `model_list`, and `model_list` on any service other than `litellm`, fail config validation.

### Database

- By default (`database: none`) LiteLLM has no database: no data volume, nothing is kept across `devstack down`, and there is no admin UI.
- `database: postgres` runs it on its own `litellm` database in the project's `postgres`, which a one-shot `litellm-db` container creates when it is missing. `postgres` is added to the stack when it is not listed. Models and keys survive `down` and `up`. Models added through the admin UI or the API are kept in that database. The admin UI is at `http://litellm.<project>.localhost/ui`, and logs in with `user` and `password`.
- The checklist offers the same choice as `(x) no database` and `( ) use the PostgreSQL database`.

### Model sync (postgres mode only)

When an `up` ends with LiteLLM running in postgres mode and the project's Ollama reachable, `up` adds each Ollama model that LiteLLM has no model of that exact name for. It adds it under the bare name, routed to `ollama/<model>` at Ollama as it runs at that moment. The `:latest` tag is dropped from the name (`llama3.2:latest` becomes `llama3.2`); any other tag is kept. Each model added prints `litellm: added model "<name>"`, and nothing prints when none is added. This runs whether or not that `up` started LiteLLM or Ollama.

- A successful `devstack ollama pull` runs the same sync after all its pulls finish, when LiteLLM runs in postgres mode. Otherwise `ollama pull` behaves as before.
- The sync only adds. It never edits or deletes a LiteLLM model, including models added in the admin UI and models no longer in Ollama.
- If a model cannot be added, the command exits with status 1 and a `devstack:` message naming the model and the reason. The containers keep running, and a later `up` tries again.

### Cache and traces

- `cache: true` makes LiteLLM cache its responses in the project's `redis`, reached at `redis:6379` on the stack network, so a repeated identical request is answered from Redis. The default is `false`, and `cache` on any other service fails config validation.
- `up` fails before anything starts when `cache: true` and `redis` is neither among the services being started nor running. The message names `redis`. In the checklist, ticking `[ ] cache responses in Redis` also checks `redis`, unless it is checked already or running.
- When lgtm is in the stack at the time the LiteLLM container is created (among the services `up` starts, or already running), each LLM call is sent to lgtm as an OpenTelemetry trace, to lgtm's OTLP/HTTP receiver at `lgtm:4318`, under the service name `litellm`. The traces show up in Grafana's Tempo data source. Without lgtm, no telemetry is sent.

### Changing LiteLLM's settings

The routes, cache and traces are written when the container is created. `up` never recreates a running LiteLLM, so after changing `devstack.yaml` or the stack, run `devstack down` and then `devstack up`. The first start can be slow while LiteLLM creates its tables. If it is not healthy in time, `up` suggests a longer `--timeout`.

`devstack config create` writes `database: postgres` and `cache: true` for LiteLLM when it runs with them, and its `model_list` entries as `devstack.yaml` has them.

## n8n

`n8n` runs the [n8n](https://n8n.io) workflow automation editor (image `docker.n8n.io/n8nio/n8n:3.7.6`) as one container. It is served only through the proxy, at `http://n8n.<project>.localhost` (plus the proxy port when it is not 80), with no host port. `up` waits until n8n's readiness endpoint answers. Its telemetry, diagnostics, version notifications and personalization are turned off.

```yaml
services:
  n8n:
    database: postgres          # sqlite (default) or postgres
    queue: true                 # default false: queue mode, needs database: postgres
    workers: 2                  # 1 to 8, default 1: needs queue: true
    workflows: n8n-workflows    # folder of workflow .json files, relative to the project folder
    credentials:
      email: me@example.com     # default admin@example.com
      password: Myp4ssword      # default Devstack-admin1
```

- **Owner login.** `email` and `password` are the owner account. On a fresh stack the editor shows a login page, not the owner setup screen. The password must be 8 to 64 characters, with a digit and an uppercase letter, and the email must be an email address; otherwise config validation fails before anything starts, naming the rule. n8n is given only the password's bcrypt hash, so the plain password does not appear in the container's environment or labels.
- **Owner login applied on every start.** n8n takes the owner email and password from `devstack.yaml` each time its container starts. So after changing them, `devstack down` and `devstack up` (data volume kept) log in with the new ones and the old ones fail. Unlike other credential overrides, this does not need `devstack down --volumes`.
- **URLs.** The editor links, OAuth callback URLs and webhook URLs use `http://n8n.<project>.localhost`. `up` and `status` print the editor URL, the webhook base URL (`http://n8n.<project>.localhost/webhook`) and the owner login. A webhook path `<path>` of an active workflow is `$N8N_WEBHOOK_URL/<path>`, also from a container on the stack network.
- **Database.** By default n8n keeps its workflows, credentials and execution history in SQLite, in the `n8n-data` volume. They survive `down` and are deleted by `down --volumes`. With `database: postgres`, they are kept in the `n8n` database of the project's `postgres`, which is created when missing. `postgres` is added to the stack when it is not listed. devstack fixes n8n's encryption key, so credentials saved in n8n still work after `down` and `up`, with either database. `devstack up n8n` with names uses SQLite, as for the other database services.
- **Queue mode.** `queue: true` runs n8n as the main container plus `workers` worker containers (`n8n-worker-1` and so on), all on the project's `postgres` and `redis`. Runs started in the editor are executed by a worker too. `up` fails before anything starts when `redis` is neither in the stack nor running, naming `redis` and the `queue` key. `devstack status` lists the workers with their state, and `devstack logs n8n` shows the main container and every worker. `up` and `status` print `queue mode, <n> worker(s)`. Like `database`, `queue` and `workers` apply only when `up` runs without names; the checklist's queue row turns queue mode on with one worker (see [Choosing services for `up`](#choosing-services-for-up)).
- **Email.** When `mailpit` is in the stack at the time n8n's container is created, n8n sends its own email (user invitations, password resets) through Mailpit's SMTP port, so it arrives in Mailpit, and `up` and `status` say that email goes to Mailpit. Without `mailpit`, n8n's email sending is off, and an invitation still works through the copy-link option. Like the other settings of the container, this is fixed at creation.
- **Pre-created credentials.** Each `up` that ends with n8n running adds a credential to n8n for each of these services running in the project, named after the service. The credentials use the stack-network hostnames and ports and the configured credentials.
  - `postgres` and `postgres (reader)` (with `replica`), `mysql` and `mysql (reader)`, `redis`, `mongodb`, `rabbitmq`, `kafka`, `mailpit` (SMTP).
  - `ollama` points at the container, or at `http://host.docker.internal:<api port>` when Ollama runs on the host (`host: true`).
  - `litellm` is an OpenAI credential with base URL `http://litellm.<project>.localhost/v1` and the master key as its key.
  - A credential is added only when n8n has no credential with that name and type. devstack never edits or deletes an n8n credential, including ones you changed or ones for services no longer in the stack. This runs whether or not that `up` started n8n, so `devstack up postgres` after n8n adds the `postgres` credential then. Each credential added prints `n8n: added credential "<name>"`.
  - If a credential cannot be added, `up` exits 1 naming the credential and the reason. The containers keep running, and a later `up` tries again.
- **Workflow import.** `workflows` names a folder relative to the project folder; it must exist, and `workflows` on another service fails config validation. Each `up` that ends with n8n running imports each `.json` file directly in that folder (subfolders are skipped) whose workflow n8n does not have yet, and prints `n8n: imported workflow "<name>"` for each.
  - A workflow is present when n8n has one with the file's `id`. A file without an `id` is present when n8n has one with the same name. Workflows that are present are never changed, including ones you edited in n8n. Imported workflows keep the file's `id`.
  - Imported workflows are inactive, even when the file marks them active.
  - A file that is not valid JSON, or that lacks a `name`, a `nodes` array or a `connections` object, or whose `id` is not a string, makes `up` exit 1 naming the file and the reason, after the other files are imported. The containers keep running.
  - The login rate limit of n8n (429) is waited out, both here and for the pre-created credentials.
- **Environment.** `devstack env` prints `N8N_URL`, `N8N_WEBHOOK_URL`, `N8N_OWNER_EMAIL` and `N8N_OWNER_PASSWORD`. `devstack project compose` prints the same four keys, with the URLs on the proxy hostname and port 80, for the `app` container.
- **Settings fixed at creation.** The database, queue mode, workers and Mailpit email are set when the container is created. Changing them for a running n8n takes effect only after `devstack down` and `devstack up`, and data is not moved between SQLite and postgres. Pre-created credentials and workflow import are applied on every `up` that ends with n8n running, so they need no `down`.
- **`config create`.** Writes the settings above, and its limit on the owner password is described in [Saving the running stack](#saving-the-running-stack).

## Activepieces

`activepieces` runs the [Activepieces](https://www.activepieces.com) workflow automation builder (image `activepieces/activepieces:0.95.0`) as one container. It is served only through the proxy, at `http://activepieces.<project>.localhost` (plus the proxy port when it is not 80), with no host port. `up` waits until Activepieces' health endpoint answers. Its telemetry is turned off. Like `n8n`, it is in the `AI Agents` group of the checklist.

```yaml
services:
  activepieces:
    database: postgres          # pglite (default) or postgres
    queue: true                 # default false: queue mode, needs database: postgres
    workers: 2                  # 1 to 8, default 1: needs queue: true
    flows: activepieces-flows   # folder of flow .json files, relative to the project folder
    credentials:
      email: me@example.com     # default admin@example.com
      password: Myp4ssword!     # default Devstack-admin1
```

- **Login.** `email` and `password` are the admin account, which devstack signs up once through Activepieces' own sign-up, with the name `Devstack Admin`, when Activepieces has no user yet. On a fresh stack the UI shows a sign-in page, not a sign-up screen. The password must be 8 to 64 characters, with a lowercase letter, an uppercase letter, a digit and a special character, and the email must be an email address; otherwise config validation fails before anything starts, naming the rule.
- **Login changes.** Activepieces cannot re-apply a login from settings, so a changed `email` or `password` applies only to a new data volume (`devstack down --volumes`, then `up`). When the configured login no longer signs in, `up` prints `activepieces: the admin login in devstack.yaml applies only to a new data volume; run devstack down --volumes to reset`, leaves the admin alone, skips connections and flow import, and exits 0.
- **URLs.** Links, OAuth redirect URLs and webhook URLs use `http://activepieces.<project>.localhost`. `up` and `status` print the UI URL, the webhook base URL (`http://activepieces.<project>.localhost/api/v1/webhooks`) and the admin login. The webhook URL of an enabled flow is `$ACTIVEPIECES_WEBHOOK_URL/<flow id>`, also from a container on the stack network.
- **Database.** By default Activepieces keeps its flows, connections and run history in its embedded PGlite database, in the `activepieces-data` volume, with an in-memory queue. They survive `down` and are deleted by `down --volumes`. With `database: postgres`, they are kept in the `activepieces` database of the project's `postgres`, which is created when missing. `postgres` is added to the stack when it is not listed. devstack fixes Activepieces' encryption key and JWT secret, so connections saved in Activepieces still open, and signed-in sessions stay valid, after `down` and `up`, with either database. `devstack up activepieces` with names uses PGlite, as for the other database services.
- **Queue mode.** `queue: true` runs Activepieces as the main container (UI, API and webhooks) plus `workers` worker containers (`activepieces-worker-1` and so on) that run the flows, all on the project's `postgres` and `redis`. `up` fails before anything starts when `redis` is neither in the stack nor running, naming `redis` and the `queue` key. `devstack status` lists the workers with their state, and `devstack logs activepieces` shows the main container and every worker. `up` and `status` print `queue mode, <n> worker(s)`. Like `database`, `queue` and `workers` apply only when `up` runs without names; the checklist's queue row turns queue mode on with one worker. Activepieces uses Redis database 1, so it can share the project's `redis` with an `n8n` in queue mode.
- **Email.** When `mailpit` is in the stack at the time Activepieces' container is created, the emails Activepieces sends itself (user invitations) go through Mailpit's SMTP port, so they arrive in Mailpit, and `up` and `status` say that email goes to Mailpit. Without `mailpit`, email sending is off and the UI still starts and signs in. Like the other settings of the container, this is fixed at creation.
- **Pre-created connections.** Each `up` that ends with Activepieces running and signed in adds a connection to the admin's project for each of these services running in the project, for the matching Activepieces piece, named after the service: `postgres` and `postgres (reader)` (with `replica`), `mysql` and `mysql (reader)`, `mongodb`, `rabbitmq`, `kafka`, and `mailpit` (the SMTP piece). The connections use the stack-network hostnames and ports and the configured credentials. There is none for `redis`, `ollama`, `litellm` or any other service.
  - Activepieces checks each connection by connecting to the service when it is saved, and a flow step that uses it reaches the service.
  - Each connection gets the external id `devstack-` followed by its name in lowercase with runs of other characters turned into `-`: `devstack-postgres`, `devstack-postgres-reader`, `devstack-mysql-reader`, `devstack-mailpit`. If that id is already used in the project, `-2`, `-3` and so on are added. A flow file refers to a connection by this external id, such as `{{connections['devstack-postgres']}}`; a reference by the display name, such as `{{connections['postgres']}}`, fails in Activepieces with `ConnectionNotFound`.
  - A connection is added only when the project has no connection with that name for that piece. devstack never edits or deletes a connection, including ones you changed and ones for services no longer in the stack. This runs whether or not that `up` started Activepieces, so `devstack up postgres` after Activepieces adds the `postgres` connection then. Each connection added prints `activepieces: added connection "<name>"`, and nothing is printed when none is added.
  - Activepieces downloads its pieces from the internet on its first start, which takes a few minutes. `up` waits for the piece it needs (up to four minutes, printing `activepieces: waiting for Activepieces to load its pieces` once). If a connection cannot be added, including when its piece never loads because there is no internet access, `up` exits 1 with a `devstack:` error naming the connection and the reason. The containers keep running, and a later `up` tries again.
- **Flow import.** `flows` names a folder relative to the project folder; it must exist, and `flows` on another service fails config validation. Each `up` that ends with Activepieces running and signed in imports each `.json` file directly in that folder (subfolders are skipped) whose flow the project does not have yet, and prints `activepieces: imported flow "<flow name>"` for each. A folder with no `.json` files imports nothing and prints nothing. The files are what the flow menu's Export writes.
  - A flow is present when the project has a flow with the file's display name. Flows that are present are never changed, including ones you edited in Activepieces.
  - Imported flows are disabled (not published), even when the file was exported from an enabled flow.
  - A step in a file that uses a pre-created connection must name it by its external id (see **Pre-created connections** above), not by its display name. devstack does not rewrite these references.
  - A file that is not valid JSON, or is not a flow export (it needs a non-empty `flows` list whose flows have a `displayName` and a `trigger`), or that Activepieces refuses, makes `up` exit 1 naming the file and the reason, after the other files are imported. The containers keep running.
- **Environment.** `devstack env` prints `ACTIVEPIECES_URL`, `ACTIVEPIECES_WEBHOOK_URL`, `ACTIVEPIECES_ADMIN_EMAIL` and `ACTIVEPIECES_ADMIN_PASSWORD`. `devstack project compose` prints the same four keys, with the URLs on the proxy hostname and port 80, for the `app` container.
- **First start.** The first start runs database migrations and loads pieces and can take a minute or more; if the health wait times out, pass a longer `--timeout`.
- **Settings fixed at creation.** The database, queue mode, workers and Mailpit email are set when the container is created. Changing them for a running Activepieces takes effect only after `devstack down` and `devstack up`, and data is not moved between PGlite and postgres. Connections and flow import are applied on every `up` that ends with Activepieces running, so they need no `down`.
- **`config create`.** Writes the settings above, and its limit on the admin password is described in [Saving the running stack](#saving-the-running-stack).

## Docker Swarm on Lima

`devstack swarm` runs one standalone Docker Swarm on your Mac, made of Lima VMs. It is separate from the project stacks: it is not tied to a folder, so every `swarm` command works from any folder, and it needs no running local Docker daemon (only the `docker` CLI). Only one cluster can exist per machine.

Requirements: `limactl` (Lima 1.0 or newer) on the PATH. Install it with `brew install lima`, or update it with `brew upgrade lima`. Every `swarm` command checks this first and fails with that hint otherwise.

| Command | What it does |
|---|---|
| `devstack swarm create [flags]` | Creates the VMs, forms the Swarm and adds the docker context. Waits until every node is `Ready`, then prints the status. |
| `devstack swarm start [--timeout 10m]` | Starts the stopped VMs, managers first, and waits until every node is `Ready`. |
| `devstack swarm stop` | Stops the VMs, workers first and managers last. The VMs, the Swarm state and the docker context are kept. |
| `devstack swarm status` | Prints one row per expected node, then `context: devstack-swarm`. |
| `devstack swarm delete` | Deletes every `devstack-swarm-*` VM, the recorded node counts and the docker context, without asking. |

`create` flags:

| Flag | Default | Allowed |
|---|---|---|
| `--managers` | 1 | 1, 3 or 5 |
| `--workers` | 2 | 0 to 5 |
| `--cpus` | 2 | 1 or more, per VM |
| `--memory` | `2GiB` | 1GiB or more, per VM |
| `--disk` | `20GiB` | 10GiB or more, per VM |
| `--timeout` | `10m` | Go duration; how long to wait for every node to be `Ready` |

Sizes are `<number>` followed by `MiB`, `GiB`, `MB` or `GB`, such as `1024MiB` or `4GiB`. A flag outside its limits fails with a `devstack:` message naming the flag and its allowed values, before any VM is created.

```sh
devstack swarm create                            # 1 manager + 2 workers
devstack swarm create --managers 3 --workers 0   # 3 managers
devstack swarm status
docker --context devstack-swarm node ls
docker --context devstack-swarm service create --publish 8080:80 --replicas 3 nginx
curl http://127.0.0.1:8080
devstack swarm stop
devstack swarm start
devstack swarm delete
```

### Nodes and VMs

- VMs are named `devstack-swarm-manager-<n>` and `devstack-swarm-worker-<n>`, numbered from 1, and the hostname matches. Each runs Ubuntu 24.04 (vz) on the Lima `user-v2` network, with rootful Docker Engine 27.5.1 installed on every node. No sudo is needed on the Mac.
- `status` columns are NAME, ROLE, VM (`running`, `stopped` or `missing`), SWARM (`ready`, `down` or `not joined`), CPUS and MEMORY. With no cluster it prints `no swarm cluster`.
- The node counts chosen at `create` are saved in `~/.config/devstack/swarm.json`, so `status`, `start` and `create` know which nodes should exist even if a VM was deleted by hand. `delete` removes the file.

### Docker context

`create` adds a docker context named `devstack-swarm` that points at the Docker socket of `devstack-swarm-manager-1`. It never makes it the current context. Use it per command with `docker --context devstack-swarm ...`, or switch with `docker context use devstack-swarm`. `delete` removes it, and first switches to `default` if it was current.

### Reaching services

Only `devstack-swarm-manager-1` forwards ports to `127.0.0.1` on the Mac, and the Swarm routing mesh sends the traffic to a node running the task. So a published port such as `--publish 8080:80` answers on `http://127.0.0.1:8080` whichever node runs the replicas. Devstack does not check whether the host port is already in use. IPv6 is disabled inside the VMs so that this forwarding reaches the routing mesh.

### Running `create` again

- Healthy cluster: creates nothing, prints the status and exits 0.
- `--managers` or `--workers` different from the existing cluster: fails naming the existing and requested counts, and suggests `devstack swarm delete`. No VM changes.
- Any node VM stopped: fails naming the stopped nodes and suggests `devstack swarm start`. No VM changes.
- A node VM missing (deleted by hand, or an earlier `create` failed partway): creates only the missing VMs and joins them with their original role. `--cpus`, `--memory` and `--disk` apply to these new VMs only; existing VMs keep their size.
- If no manager of the Swarm survives, it fails and suggests `devstack swarm delete`, then `devstack swarm create`.

### Other behavior

- `start` with no cluster fails and suggests `devstack swarm create`. With some VMs missing, it starts the existing ones, then fails naming the missing nodes and suggests `devstack swarm create`.
- `stop`, `status` and `delete` with no cluster print `no swarm cluster` and exit 0. `stop` on an already-stopped cluster exits 0.
- If nodes are not all `Ready` within `--timeout` (`create` and `start`), the command fails naming the nodes that are not ready and suggests `devstack swarm status`. The VMs are left as they are.
- Errors from `limactl` or `docker` include the node name and the tool's last message.
- Deploying devstack catalog services to the Swarm, proxy routing for Swarm services, resizing VMs and more than one cluster are not supported.

## Data and isolation

- Each project's stack is named after its folder, with a short hash of the full path, so two folders with the same name get separate stacks.
- Data lives in named Docker volumes owned by that stack.
- `devstack down` removes containers and keeps data. `devstack down --volumes` also deletes the project's data.
- The proxy is shared by every project. It holds no data.

## `env` output

`devstack env` prints a line for each setting of every service that has a container, including ones that are still starting or unhealthy. URLs of services behind the proxy use their hostnames. Stopped services are skipped, and with nothing running it prints nothing and exits 0. Values are quoted only when a `.env` reader, or a shell, would misread them. Devstack never writes `.env` itself, so append the output yourself, for example with `devstack env >> .env`.

## `project compose` output

`devstack project compose` prints a Compose file to stdout (redirect it yourself, for example to `compose.app.yaml`). It has one `app` service with `build: .`, `host.docker.internal` mapped to the host gateway, and the project's stack network declared as external under its real name, so start the stack with `devstack up` first. Its `environment:` block has the keys `devstack env` prints, with values that reach each service by its container name and container port (for example `REDIS_URL: redis://redis:6379`, `KAFKA_BROKERS: kafka:19092`), or, for services behind the proxy, by their proxy hostname on port 80 (for example `AWS_ENDPOINT_URL: http://floci.myapp.localhost`), which the proxy answers on the stack network. Stopped services are left out. Ollama on the host (`host: true` in `devstack.yaml`, no Ollama container) is included and reached as `http://host.docker.internal:<api port>`. With no service that has a container the command fails and prints nothing. Edit the build context, ports and command in the output to suit your app.

## Testing

```sh
go test ./...
go test -tags integration ./internal/stack ./internal/cli
```

The integration tests need a running Docker and a free port 80 (or the proxy already on it). They pull every catalog image and start each service, so they are slow.

```sh
go test -tags swarm -timeout 40m ./internal/cli
```

The swarm tests boot real Lima VMs and are slow. They need `limactl` and `docker` on the PATH and fail if a `devstack-swarm` VM already exists. They delete the VMs, the `devstack-swarm` context and the recorded node counts when they end. `-tags integration` does not run them.

### Documentation site

The documentation site at https://devstack.rgomes.me/ is built from this README: each `##` section except `Testing` becomes a page, so edit the README and never the generated pages. To preview it locally with [Bun](https://bun.sh):

```sh
cd site && bun install && bun run dev
```

Pushing a README or `site/` change to `main` republishes the site (`.github/workflows/pages.yml`). `bun run build` also fails on any README link to a missing anchor or file.
