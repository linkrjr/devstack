# devstack: config create, checklist sub-options, project compose and host Ollama

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, go test (unit) and go test -tags integration (Docker)

## Problem
A stack started by naming services or ticking the checklist can't be saved, so it has to be rebuilt by hand next time. The checklist asks follow-up y/N questions after you confirm, which is easy to get wrong. A project running in its own container has no ready-made way to reach the devstack services. Developers who already run Ollama on their Mac must also run a second copy in Docker, and they can't list or add models without editing config and running `up` again.

## User stories
- As a developer, I can save the services that are running now to devstack.yaml, so the next `up` recreates the same stack.
- As a developer, I can pick options such as read replication or host Ollama in the checklist, right under the service they belong to.
- As a developer, I can get an example docker compose file for my project's container that reaches every running devstack service.
- As a developer, I can use the Ollama already running on my host instead of a container, and devstack containers and my project's container can reach it.
- As a developer, I can list the project's Ollama models and pull a new one without restarting anything or running `up`.

## Acceptance criteria
- AC1: `devstack config create` writes devstack.yaml with every service that has a container (running, starting or unhealthy). Stopped services are left out.
- AC2: The generated file lists version, ports and credentials only where they differ from the catalog defaults. It sets `replica: true` for a service that runs a reader, lists ollama's `models` as the models currently in the project's Ollama, and sets `host: true` for ollama when the existing devstack.yaml already sets it and the host Ollama is reachable.
- AC3: `devstack down` followed by `devstack up` with the generated file starts the same services with the same settings.
- AC4: If devstack.yaml exists, `config create` fails with a `devstack:` error that names the file, and the file is unchanged. With `--force`, the file is overwritten.
- AC5: With no service that has a container, `config create` fails with a `devstack:` error and writes no file.
- AC6: In the checklist, checking `postgres` or `mysql` shows an indented `[ ] setup read-write replication` row right under it. Checking `ollama` shows `[ ] use Ollama running on the host`.
- AC7: A sub-option row is a cursor stop, and space toggles it. Unchecking the parent hides the row and clears its tick. Re-checking the parent shows the row unticked.
- AC8: After confirming the checklist, no `Run <service> with a read replica? [y/N]` question is asked. Ticked sub-options apply directly.
- AC9: `ollama: host: true` in devstack.yaml makes `up` start no ollama container. `host` on any service other than ollama fails with a config error.
- AC10: With host Ollama, `up` fails with a `devstack:` error and a hint to start Ollama on the host if the host API does not answer on the `api` port (default 11434).
- AC11: With host Ollama, `up` fails with a `devstack:` error and a hint (set `OLLAMA_HOST=0.0.0.0` for the host Ollama and restart it) if a container cannot reach `http://host.docker.internal:<api port>`.
- AC12: With host Ollama, `up` pulls the missing `models` into the host Ollama with the same output and failure rules as the container mode.
- AC13: Every devstack container can resolve `host.docker.internal` to the host, on Docker Desktop, OrbStack and Colima.
- AC14: With host Ollama, `status` shows ollama as host-backed, with the state `running` when reachable and `unreachable` otherwise. `env` prints `OLLAMA_HOST=http://localhost:<api port>`. `down` and `down --volumes` never touch the host Ollama.
- AC15: `devstack ollama ls` prints the project Ollama's models as a NAME / SIZE / MODIFIED table. With no models it prints `no models` and exits 0.
- AC16: `devstack ollama pull <model>...` downloads each named model into the project's Ollama with the same progress output as `up`. It never restarts any container and never edits devstack.yaml.
- AC17: `ollama ls` and `ollama pull` fail with a `devstack:` error suggesting `devstack up ollama` when the project's Ollama (container, or host with `host: true`) is not reachable. A model that doesn't exist fails `pull` with the model name and Ollama's message.
- AC18: `devstack project compose` prints valid docker compose YAML to stdout with one `app` service (`build: .`). That service joins the project stack's network as an external network, maps `host.docker.internal` to the host gateway, and has an `environment:` block.
- AC19: The `environment:` block holds the same keys `devstack env` prints, with values rewritten to reach services by in-network hostname and container port. Host Ollama is reached through `host.docker.internal`.
- AC20: An `app` container started from that output can connect to every running service, including Kafka.
- AC21: With no service that has a container, `project compose` fails with a `devstack:` error suggesting `devstack up` and prints no YAML.
- AC22: All existing commands, flags, devstack.yaml keys, ports, credentials and env keys behave as before. Kafka is still reachable from the host at `localhost:9092`.

## Detailed behaviour

### config create
- Run from the project folder. It reads the project's containers to find which services run and with which settings.
- Output is a normal devstack.yaml that passes the same validation `up` applies. A service using only defaults is written as `name:` with nothing after it.
- Success prints the path written and the services included.
- Errors: file exists without `--force`; no service has a container; Docker not reachable (same message as other commands).

### up: checklist
- Rows appear in catalog order. A checked service that has a sub-option gets its indented sub-row right under it:
  ```
  > [x] postgres   PostgreSQL relational database
      [ ] setup read-write replication
    [ ] mysql      MySQL relational database
  ```
- Up/down move over all visible rows, including sub-rows. Space toggles the row under the cursor. Enter confirms and Esc/Ctrl-C cancels, as today.
- Unchecking a parent while its sub-row is highlighted moves the cursor to the parent.
- Sub-options:
  - postgres, mysql: "setup read-write replication". Same effect as `replica: true`.
  - ollama: "use Ollama running on the host". Same effect as `host: true`.
- Rows still never wrap. The redraw handles the row count changing as sub-rows appear and disappear.
- Names on the command line still run a single node in container mode, with no questions.

### Host Ollama
- Turned on by `ollama: host: true` in devstack.yaml or by the checklist sub-option. Default: container mode.
- `ports: api:` sets the port the host Ollama listens on (default 11434). In host mode devstack does not publish that port. It only checks that something answers there.
- `up` order with host Ollama: the usual checks, then the host API check, then the in-container reachability check (a short-lived container using the same host-gateway mapping), then the model pulls. The host checks count toward `--timeout`. Pulls do not.
- `up` and `status` print the API URL for the host (`http://localhost:<port>`), the URL for containers (`http://host.docker.internal:<port>`) and the model list.
- Every container devstack starts carries the `host.docker.internal` → host-gateway mapping, in both modes.

### ollama ls / ollama pull
- Target: the project's ollama container when it is running in container mode, otherwise the host Ollama when devstack.yaml has `host: true`.
- `pull` accepts one or more names, checked with the same rules as `models` (not empty, not starting with `-`). Duplicates are pulled once. Models are pulled in order, and pulling stops at the first failure. A model already present prints `ready`.
- Ctrl-C during `pull` stops the command. The download carries on inside Ollama, as in `up`.

### project compose
- Prints YAML to stdout only. The user redirects it, for example `devstack project compose > compose.yaml`.
- Contents: a header comment saying it was generated by devstack and that the stack must be up first; one `app` service with `build: .`; the stack's network declared as external under its real name; `extra_hosts: ["host.docker.internal:host-gateway"]`; and `environment:` with the rewritten env keys. Comments mark lines to edit (build context, ports, command).
- Kafka gets a second listener for clients on the stack's network, and the compose output's Kafka address points to it. The `localhost:9092` host listener is unchanged.
- Replicas: both writer and reader URLs are rewritten to their in-network hostnames.
- Only services that have a container are included.

## Access and permissions
Local single-user CLI. Anyone who can run devstack and reach Docker can use every command. No new permissions.

## Business rules
- `config create`: writes only `./devstack.yaml`, never searches parent folders, overwrites only with `--force`.
- `host` is boolean, allowed only on ollama, default false.
- Host checks: the host API check and the container reachability check must both pass before model pulls start.
- `ollama pull` names: same validation as `models`.
- `project compose`: values come from what is running now, not from devstack.yaml alone.
- Every error exits 1 with a `devstack:` message.

## Scope
- In scope: `config create [--force]`; checklist sub-options (replication, host Ollama) replacing the y/N prompts; `host: true` for ollama with reachability checks from host and container; host-gateway mapping on all devstack containers; `ollama ls`; `ollama pull <model>...`; `project compose`; Kafka in-network listener; README updates.
- Out of scope: GPU Ollama; devstack starting or stopping the host Ollama; removing models (`ollama rm`); `pull` editing devstack.yaml; more than one service in the compose output; writing the compose output to a file.
- Must stay unchanged: existing commands and flags; existing devstack.yaml keys and validation; default ports, credentials and env keys; names on the command line run a single node; Kafka reachable at `localhost:9092` from the host; data volumes and `down` behaviour for container services.
