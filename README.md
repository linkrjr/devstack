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

Every error exits with status 1 and a `devstack:` message.

### Choosing services for `up`

1. Names on the command line win.
2. Otherwise, services listed in `devstack.yaml` in the current folder. The file is not searched for in parent folders.
3. Otherwise, an interactive checklist. Up and down arrows move, space toggles, enter confirms, and Esc or Ctrl-C cancels. Confirming with nothing checked starts nothing. The checklist needs a terminal on stdin.

If `devstack.yaml` exists but lists no services, `up` fails instead of showing the checklist.

Unknown service names fail before anything starts. The error lists the unknown names and the valid ones.

`up` runs in this order: check Docker, validate the config and names, check host ports, pull missing images, start the services, wait for health, print connection details.

- A host port that is already in use, or that two services both want, fails `up` before anything starts. The error names the port, the service and the `devstack.yaml` key to change.
- `up` only reports success once every started service is healthy. Image pulls do not count toward the timeout. `--timeout` (a Go duration such as `90s` or `5m`) limits the health wait only and defaults to 120s.
- If a service is not healthy in time, `up` names it, and suggests `devstack logs <service>` and checking Docker's memory allocation.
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
- Unknown keys, bad YAML, more than one YAML document, unknown services, unknown port or credential names, empty values, and out-of-range ports (1-65535) fail the command before anything starts.
- `elk`: the `user` credential cannot be overridden. The `password` must be at least 6 characters and contain no whitespace.
- `forgejo`: the `password` must be at least 8 characters.

### Changing config

Editing `devstack.yaml` does not change containers that are already running, and `up` does not recreate them. After changing ports, version or credentials, run `devstack down` and then `devstack up`.

Credential overrides take effect only when a service's data volume is first created. For a service that already has data, run `devstack down --volumes` and then `devstack up`, or the old credentials stay in the volume. `floci-aws` credentials are only printed for your app to use; the emulator does not read them.

## Services

Default host ports are published on `127.0.0.1` only.

| Service | Version | Host ports (name: default) | Default credentials | Data kept across `down` |
|---|---|---|---|---|
| `floci-aws` | 2.4.0 | api: 4566 | `access_key_id`=test, `secret_access_key`=test, `region`=us-east-1 | yes |
| `postgres` | 18 | postgres: 5432 | `user`=postgres, `password`=postgres, `database`=postgres | yes |
| `redis` | 8 | redis: 6379 | none | yes |
| `rabbitmq` | 4 (`-management` image) | amqp: 5672, ui: 15672 | `user`=guest, `password`=guest | yes |
| `mailpit` | v1 | smtp: 1025, ui: 8025 | none | yes |
| `elk` | 8.19.23 | elasticsearch: 9200, logstash: 5044, kibana: 5601 | `user`=elastic (fixed), `password`=changeme | yes |
| `vault` | 1.21 | api: 8200 | `token`=root | no |
| `kafka` | 4.2.2 | broker: 9092 | none | yes |
| `forgejo` | 17 | http: 3000, ssh: 2222 | `user`=devstack, `password`=devstack-admin | yes |

- `elk` runs Elasticsearch, Logstash and Kibana as one service. Logstash runs its default pipeline (beats input, stdout output), so it does not forward logs to Elasticsearch.
- `vault` runs in dev mode with no data volume, so its secrets are lost on `down`.
- `kafka` is a single KRaft node advertised at `localhost:9092`.
- `forgejo` creates its admin account from `user` and `password`, and serves git over SSH on host port 2222.

## Data and isolation

- Each project's stack is named after its folder, with a short hash of the full path, so two folders with the same name get separate stacks.
- Data lives in named Docker volumes owned by that stack.
- `devstack down` removes containers and keeps data. `devstack down --volumes` also deletes the project's data.

## `env` output

`devstack env` prints a line for each setting of every service that has a container, including ones that are still starting or unhealthy. Stopped services are skipped, and with nothing running it prints nothing and exits 0. Values are quoted only when a `.env` reader would misread them. Devstack never writes `.env` itself, so append the output yourself, for example with `devstack env >> .env`.

## Testing

```sh
go test ./...
go test -tags integration ./internal/stack
```

The integration tests need a running Docker. They pull every catalog image and start each service, so they are slow.
