# Local dev infrastructure (devstack)

Type: FEATURE
Tech stack: Go command-line tool, `go test`, Docker Compose against any Docker-compatible runtime on macOS (Docker Desktop, OrbStack, Colima). No datastore of its own.

## Problem
Setting up the backing services a project needs (databases, queues, mail, AWS emulation, secrets, git hosting) by hand is slow and inconsistent. A single command that lets a developer pick from a catalog of ready-to-run services, starts them per project, and hands back connection details removes that setup work.

## User stories
- As a developer, I can pick services from a checklist so that I can start what I need without remembering names.
- As a developer, I can run `devstack up postgres redis` so that I can start services from scripts or muscle memory.
- As a developer, I can commit a config file listing my project's services and overrides so that `devstack up` always starts the same stack.
- As a developer, I can see what's running and how to connect to it so that I can wire my app up quickly.
- As a developer, I can export connection details as environment variables so that I can drop them into a `.env` file.
- As a developer, I can stop my stack and keep my data, or wipe it on purpose.

## Acceptance criteria
- AC1: `devstack list` prints every catalog service with its name, a one-line description, default version and default host port(s).
- AC2: `devstack up <service>...` starts exactly the named services and none others.
- AC3: `devstack up` with no names, in a folder with a config file, starts the services listed in that file.
- AC4: `devstack up` with no names and no config file shows an interactive checklist of the catalog; confirming starts the checked services; confirming with nothing checked exits without starting anything and says so.
- AC5: Names given on the command line take precedence over the config file.
- AC6: An unknown service name (on the command line or in the config file) makes the command fail before anything starts, listing the unknown name(s) and the valid names.
- AC7: `up` shows per-service progress and only reports success once every started service passes its health check.
- AC8: If any service is not healthy within the timeout (default 120 seconds), `up` fails, names the unhealthy service(s), and suggests checking `devstack logs <service>` and Docker's memory allocation.
- AC9: If a required host port is already in use, `up` fails before starting any service, naming the port, the service that needs it, and how to override the port in the config file.
- AC10: On success, `up` prints connection details (URL/host:port, credentials, web UI address where applicable) for each started service.
- AC11: `devstack status` lists the current project's services with state (running, starting, unhealthy, stopped) and their connection details; with nothing running it says so.
- AC12: `devstack env` prints `KEY=VALUE` lines for each running service's connection details, suitable for appending to a `.env` file; with nothing running it prints nothing and exits successfully.
- AC13: `devstack logs <service>` streams that service's logs; `devstack logs` with no name streams all of the project's services.
- AC14: `devstack down` stops and removes the project's services but keeps their data; a later `up` sees the same data.
- AC15: `devstack down --volumes` also deletes the project's service data; a later `up` starts fresh.
- AC16: Two project folders run independent stacks: data, containers and status of one are never shown or affected by commands run in the other.
- AC17: The config file can override host port(s), image version and credentials per service; overridden values appear in `up`, `status` and `env` output.
- AC18: If Docker is not installed or not running, every command (except `list`) exits immediately with a message saying which, and how to fix it (e.g. start Docker Desktop/OrbStack/Colima).
- AC19: An invalid config file (unreadable, bad syntax, unknown keys, wrong value types) makes the command fail before anything starts, pointing to the problem.

## Detailed behaviour

### Catalog (v1, built-in only)
| Service | What it provides | Notes |
|---|---|---|
| floci-aws | Local AWS API emulator | single endpoint for AWS SDKs |
| postgres | PostgreSQL database | |
| redis | Redis key-value store | |
| rabbitmq | RabbitMQ broker | includes management web UI |
| mailpit | SMTP catcher | SMTP port + web UI to read caught mail |
| elk | Elasticsearch, Logstash, Kibana | one selectable service that starts all three |
| vault | HashiCorp Vault | dev mode, known root token |
| kafka | Kafka broker | single node |
| forgejo | Self-hosted git forge | web UI + git over SSH/HTTP |

Each service ships with a default version, default host port(s), default credentials and a health check.

### Choosing services
Order of precedence: command-line names → project config file → interactive checklist.

The interactive checklist lists every catalog service with its description. Arrow keys move, space toggles and enter confirms. Pressing Ctrl-C or Esc cancels without starting anything.

### Project config file
The config file is optional and lives in the project root. It lists the services to start and, per service, optional overrides for host port(s), version and credentials. If no config file exists, everything uses the defaults.

### Project isolation
The stack belongs to the current folder and is named after it. All commands act only on the current folder's stack.

### `up`
1. Check that Docker is available (AC18).
2. Resolve the service list (AC3–AC6) and validate the config file (AC19).
3. Check host ports (AC9).
4. Start the services, showing a progress line per service (starting → healthy).
5. Wait for health checks (AC7, AC8).
6. Print connection details (AC10).

Running `up` while some services are already running adds the newly requested ones. Running services are left as they are.

### Empty, loading and error states
- **Empty:** `status` and `env` with nothing running (AC11, AC12). Confirming the checklist with nothing selected (AC4).
- **Loading:** `up` shows a progress line per service until each one is healthy or the timeout is reached.
- **Error:** Docker unavailable (AC18), unknown service (AC6), bad config (AC19), port in use (AC9), health timeout (AC8). Every error exits with a non-zero status and a single actionable message.

## Access and permissions
Single user on their own Mac. No authentication in the tool itself. The services use default or overridden credentials that are meant only for local development.

## Business rules
- The health-check timeout defaults to 120 seconds.
- Data persists across `down`/`up` and is deleted only with `down --volumes`.
- Port conflicts fail the run. The tool never picks a different port on its own.
- There is no memory check before starting heavy services (ELK, Kafka).
- Default credentials are fixed and documented, and are printed by `up`, `status` and `env`.

## Scope
- **In scope:** the catalog above; the `up`, `down` (with `--volumes`), `status`, `logs`, `list` and `env` commands; the interactive checklist; the project config file with port, version and credential overrides; per-project isolation; macOS with any Docker-compatible runtime; installing by building from source with `go install`.
- **Out of scope:** Linux and Windows; user-defined services; Homebrew or release installers; resetting a single service's data; checking memory before starting; writing a `.env` file automatically; picking a free port automatically.
- **Must stay unchanged:** nothing exists yet. Commands in one project must never touch another project's stack or other containers on the machine.
