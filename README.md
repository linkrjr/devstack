# devstack

`devstack` starts the backing services a project needs (databases, queues, mail, AWS emulation, secrets, git hosting) in Docker, one stack per project folder, and prints how to connect to them.

## Requirements

- macOS
- Go 1.26.3 or newer (see `go.mod`), to install
- A Docker-compatible runtime: Docker Desktop, OrbStack or Colima
- Docker Compose v2.21 or newer. Older versions fail in unclear ways, and devstack does not check the version. With Colima, install it with `brew install docker-compose`.

## Install

From the repository root:

```sh
go install ./cmd/devstack
```

This puts the `devstack` binary in `$(go env GOPATH)/bin`.

## Commands

Run `devstack` from the project folder. Commands act only on that folder's stack.

| Command | What it does |
|---|---|
| `devstack list` | Prints each catalog service with its default version, host ports and description. Does not need Docker. |
| `devstack up [--timeout 120s] [service...]` | Starts the named services, or the services in `devstack.yaml`, or the ones you pick in the checklist. Waits for health checks and prints connection details. |
| `devstack down [--volumes]` | Stops and removes the project's containers. Data is kept unless `--volumes` is given. |
| `devstack status` | Lists the project's services with their state (`running`, `starting`, `unhealthy`, `stopped`) and connection details. |
| `devstack env` | Prints `KEY=VALUE` lines for the project's services, for a `.env` file. |
| `devstack logs [service...]` | Follows the logs of the named services, or of all the project's services. Ctrl-C stops. |
| `devstack config create [--force]` | Writes `devstack.yaml` from the project's containers. See [Saving the running stack](#saving-the-running-stack). |
| `devstack ollama ls` | Lists the models in the project's Ollama as a NAME / SIZE / MODIFIED table, or prints `no models`. |
| `devstack ollama pull <model>...` | Downloads models into the project's Ollama. See [Ollama models](#ollama-models). |
| `devstack project compose` | Prints a Compose file with one `app` service that joins the stack's network and reaches the running services. See below. |

Every error exits with status 1 and a `devstack:` message.

### Choosing services for `up`

1. Names on the command line win.
2. Otherwise, services listed in `devstack.yaml` in the current folder. The file is not searched for in parent folders.
3. Otherwise, an interactive checklist. Up and down arrows move, space toggles, enter confirms, and Esc or Ctrl-C cancels. Confirming with nothing checked starts nothing. The checklist needs a terminal on stdin.

   Checking `postgres` or `mysql` shows an indented `setup read-write replication` row right under it. The row is a cursor stop, and space ticks it. Checking `ollama` shows `use Ollama running on the host` (see [Ollama on the host](#ollama-on-the-host)). Unchecking the service hides the row and clears the tick. Ticked rows apply as soon as you confirm, with no further questions.

If `devstack.yaml` exists but lists no services, `up` fails instead of showing the checklist.

Unknown service names fail before anything starts. The error lists the unknown names and the valid ones.

`up` runs in this order: check Docker, validate the config and names, check host ports, check the host Ollama (if any), pull missing images, start the services, wait for health, pull Ollama models, print connection details.

- A host port that is already in use, or that two services both want, fails `up` before anything starts. The error names the port, the service and the `devstack.yaml` key to change.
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
- `replica` is accepted only by `postgres` and `mysql`, and `models` and `host` only by `ollama`. See [Read replicas](#read-replicas), [Ollama models](#ollama-models) and [Ollama on the host](#ollama-on-the-host).
- Unknown keys, bad YAML, more than one YAML document, unknown services, unknown port or credential names, empty values, and out-of-range ports (1-65535) fail the command before anything starts.
- `elk`: the `user` credential cannot be overridden. The `password` must be at least 6 characters and contain no whitespace.
- `forgejo`: the `password` must be at least 8 characters.
- `mysql`: the `user` credential is always `root` and cannot be overridden.

### Saving the running stack

`devstack config create` writes `./devstack.yaml` from the services that have a container now (running, starting or unhealthy; stopped ones are left out), so a later `devstack down` and `devstack up` recreate the same stack. It prints the path and the services it included.

- `version`, `ports` and `credentials` are listed only where they differ from the catalog defaults. A service that uses only defaults is written as `name:`.
- `replica: true` is set for a service that runs a reader.
- `models` lists the models the project's Ollama has now. While the `ollama` container is still starting or unhealthy it cannot be asked, so `models` stays as the existing `devstack.yaml` (or the default) has it. A config cannot express an empty list, so an Ollama with no models gets no `models` key, and a later `up` pulls the default model.
- `host: true` is set for `ollama` when the existing `devstack.yaml` already sets it, there is no `ollama` container, and the host Ollama answers on the `api` port. Its `models` come from the host Ollama. A host Ollama that does not answer is left out of the file.
- The settings are the ones recorded on the containers when `up` created them, as plain JSON in the `devstack.settings` label of every container, credentials included. Anything that shows container labels (`docker ps --format '{{.Labels}}'`, Portainer, cAdvisor) shows them. The generated `devstack.yaml` holds any non-default password in plain text, so do not commit it blindly. Containers created by an older devstack record none: for those, the overrides in the existing `devstack.yaml` are used.
- It fails if `devstack.yaml` exists, unless you pass `--force` (which also replaces a file that fails validation), and it fails without writing a file if no service has a container. It only looks at the current folder.

### Changing config

Editing `devstack.yaml` does not change containers that are already running, and `up` does not recreate them. After changing ports, version or credentials, run `devstack down` and then `devstack up`.

Credential overrides take effect only when a service's data volume is first created. For a service that already has data, run `devstack down --volumes` and then `devstack up`, or the old credentials stay in the volume. `floci-aws` credentials are only printed for your app to use; the emulator does not read them.

## Services

Default host ports are published on `127.0.0.1` only.

| Service | Version | Host ports (name: default) | Default credentials | Data kept across `down` |
|---|---|---|---|---|
| `floci-aws` | 2.4.0 | api: 4566 | `access_key_id`=test, `secret_access_key`=test, `region`=us-east-1 | yes |
| `postgres` | 18 | postgres: 5432, reader: 5433 (with `replica` only) | `user`=postgres, `password`=postgres, `database`=postgres | yes |
| `mysql` | 8.4 | mysql: 3306, reader: 3307 (with `replica` only) | `user`=root (fixed), `password`=mysql, `database`=devstack | yes |
| `mongodb` | 8 | mongodb: 27017 | `user`=root, `password`=mongo | yes |
| `redis` | 8 | redis: 6379 | none | yes |
| `rabbitmq` | 4 (`-management` image) | amqp: 5672, ui: 15672 | `user`=guest, `password`=guest | yes |
| `mailpit` | v1 | smtp: 1025, ui: 8025 | none | yes |
| `elk` | 8.19.23 | elasticsearch: 9200, logstash: 5044, kibana: 5601 | `user`=elastic (fixed), `password`=changeme | yes |
| `vault` | 1.21 | api: 8200 | `token`=root | no |
| `kafka` | 4.2.2 | broker: 9092 | none | yes |
| `forgejo` | 17 | http: 3000, ssh: 2222 | `user`=devstack, `password`=devstack-admin | yes |
| `ollama` | 0.40.13 | api: 11434 | none | yes |

- `elk` runs Elasticsearch, Logstash and Kibana as one service. Logstash receives beats on 5044 and sends every event to Elasticsearch (as `elastic`, into the default data stream, for example `logs-generic-default`, which a Kibana data view can find) and to stdout, shown by `devstack logs elk`. A stack started by an older devstack needs `devstack down` and `devstack up` to get the new pipeline.
- `vault` runs in dev mode with no data volume, so its secrets are lost on `down`.
- `kafka` is a single KRaft node advertised at `localhost:9092` to the host. Containers on the stack network reach it at `kafka:19092`.
- Every container devstack starts maps `host.docker.internal` to the host. A stack started by an older devstack needs `devstack down` and `devstack up` to get the `kafka:19092` listener and this mapping, because `up` does not recreate running containers.
- `forgejo` creates its admin account from `user` and `password`, and serves git over SSH on host port 2222.
- `mongodb` is a single node with no replica set.
- `ollama` runs on the CPU only. Its models are described in [Ollama models](#ollama-models).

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

### Listing and pulling models

- `devstack ollama ls` prints the models in the project's Ollama as a table with NAME, SIZE and MODIFIED columns. With none it prints `no models` and exits 0.
- `devstack ollama pull <model>...` downloads each named model with the same `ready`, `pulling` and `pulled` output as `up`, and the same name rules as `models`. A name given twice is pulled once, in order. The first failure stops the command and names the model and Ollama's message.
- `pull` restarts no container and never edits `devstack.yaml`: add the model to `models` too if `up` should keep it. Ctrl-C stops the command, and the download keeps running inside Ollama.
- The project's Ollama is its running `ollama` container or, when there is none and `devstack.yaml` has `host: true`, the host Ollama on the `api` port. A running container wins. Both commands fail, suggesting `devstack up ollama`, when neither is reachable.

## Ollama on the host

To use the Ollama already running on your machine instead of a container, set `host: true`:

```yaml
services:
  ollama:
    host: true
    models: [llama3.2]
```

- `up` starts no `ollama` container and does not publish or port-check the API port. `ports: api:` is the port the host Ollama listens on (default 11434). `host` on any other service fails with a config error. Like `replica`, `host` applies only when `up` runs without names: `devstack up ollama` starts a container. A running `ollama` container wins over `host: true` in `status` and `env`, and `up` with `host: true` fails until you run `devstack down` to remove it.
- Devstack never starts or stops the host Ollama. `down` and `down --volumes` leave it alone.
- Ticking `use Ollama running on the host` in the checklist is not saved anywhere. `status`, `env`, `ollama ls`, `ollama pull`, `config create` and `project compose` read `host: true` from `devstack.yaml` only, so they do not see a host Ollama chosen that way. Add `host: true` to `devstack.yaml` to make them see it.
- Before anything is pulled, `up` checks that the host API answers on the `api` port, then that a short-lived container (`busybox`, with `host.docker.internal` mapped to the host gateway) can reach `http://host.docker.internal:<port>`. Both checks must pass within `--timeout`. If the first fails, start Ollama on the host. If the second fails, set `OLLAMA_HOST=0.0.0.0` for the host Ollama and restart it, because by default it only listens on localhost.
- `up` then pulls the missing `models` into the host Ollama through its HTTP API, with the same `ready`, `pulling` and `pulled` lines and failure rules as in a container. Models stay in the host Ollama after a failure.
- `up` and `status` print the API URL for the host (`http://localhost:<port>`), the URL for containers (`http://host.docker.internal:<port>`) and the model list. `status` shows `ollama (running, host)` when the host answers and `ollama (unreachable, host)` when it does not. `env` prints `OLLAMA_HOST=http://localhost:<port>`.

## Data and isolation

- Each project's stack is named after its folder, with a short hash of the full path, so two folders with the same name get separate stacks.
- Data lives in named Docker volumes owned by that stack.
- `devstack down` removes containers and keeps data. `devstack down --volumes` also deletes the project's data.

## `env` output

`devstack env` prints a line for each setting of every service that has a container, including ones that are still starting or unhealthy. Stopped services are skipped, and with nothing running it prints nothing and exits 0. Values are quoted only when a `.env` reader would misread them. Devstack never writes `.env` itself, so append the output yourself, for example with `devstack env >> .env`.

## `project compose` output

`devstack project compose` prints a Compose file to stdout (redirect it yourself, for example to `compose.app.yaml`). It has one `app` service with `build: .`, `host.docker.internal` mapped to the host gateway, and the project's stack network declared as external under its real name, so start the stack with `devstack up` first. Its `environment:` block has the keys `devstack env` prints, with values that reach each service by its container name and container port (for example `REDIS_URL: redis://redis:6379`, `KAFKA_BROKERS: kafka:19092`). Stopped services are left out. Ollama on the host (`host: true` in `devstack.yaml`, no Ollama container) is included and reached as `http://host.docker.internal:<api port>`. With no service that has a container the command fails and prints nothing. Edit the build context, ports and command in the output to suit your app.

## Testing

```sh
go test ./...
go test -tags integration ./internal/stack ./internal/cli
```

The integration tests need a running Docker. They pull every catalog image and start each service, so they are slow.
