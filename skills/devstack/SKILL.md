---
name: devstack
description: Run a project's local backing services in Docker with the devstack CLI (Postgres, MySQL, MongoDB, Redis, RabbitMQ, Kafka, Mailpit, ELK, Vault, Forgejo, AWS/GCP/Azure emulators, Keycloak, OpenFGA, NocoDB, Superset, Grafana LGTM, Ollama, LiteLLM, n8n, Activepieces). Use when a project needs any of these running locally, when wiring an app or its container to them, or when a devstack service fails.
---

`devstack` runs one stack of backing services per project folder and prints how to connect to them. Every command acts on the stack of the current folder, so run it from the project root. Errors exit 1 with a `devstack:` message that names the fix; read it before retrying.

## Shortcuts

Every command has a shortcut that runs the same command with the same arguments: `s` = `status`, `ls` = `list`, `l` = `logs`, `c` = `config`, `d` = `down`, `u` = `up`, `e` = `env`, `ol` = `ollama`, `pr` = `project`, `sw` = `swarm`. They work only as the first argument (`devstack u postgres redis`, `devstack ol pull llama3`). `devstack` prints the help screen and `devstack <command> -h` one command's help, with no Docker needed. Usage and error messages keep the full command name.

## Starting services

1. `devstack list` shows the catalog: names, default versions, host ports and proxy hostnames.
2. Start with explicit names: `devstack up postgres redis`. Or, when the project should keep the setup (versions, ports, credentials, replicas, sub-options), write `devstack.yaml` and run `devstack up` with no names. Plain `up` with neither opens an interactive checklist, which fails without a terminal.
3. `up` is done when it exits 0: every service is healthy and its connection details are printed. On a health timeout, read `devstack logs <service>` (see below), then retry with a longer `--timeout 5m`. NocoDB and Superset take a minute or more on first start.

Running `up` again adds services and leaves running ones untouched.

## Connecting an app

- `devstack env` prints `KEY=VALUE` lines for every running service. Use these values instead of guessing ports or credentials. Append them to `.env` with `devstack env >> .env` when the user wants a `.env`; devstack never writes one itself.
- `devstack status` shows each service's state (`running`, `starting`, `unhealthy`, `stopped`) and connection details.
- Web UIs and HTTP APIs live at `http://<service>.<project>.localhost`, where `<project>` is the folder name. They publish no host port.
- An app running in a container uses `devstack project compose > compose.app.yaml`: it joins the stack network with in-network addresses (`redis:6379`, `kafka:19092`). Inside containers, reach services by container name and port: `*.localhost` names are unreliable there (curl, for one, sends them to the container's own loopback).

## Logs

`devstack logs [service...]` follows until interrupted and has no tail or no-follow flag. Run it in the background and read its output after a few seconds, then stop it.

## Changing a running stack

Edits to `devstack.yaml` reach running containers only after `devstack down` then `devstack up`. Changed credentials reach a service only when its data volume is created, which needs `devstack down --volumes`: that deletes every service's data in the project, so confirm with the user first. Plain `devstack down` keeps data.

`devstack config create` writes `devstack.yaml` from the running stack. It holds non-default passwords in plain text; tell the user before it gets committed.

## Reference

[`devstack-readme.md`](devstack-readme.md) is the full manual. Read the matching section before configuring a service option: floci clouds and regions, Postgres/MySQL read replicas, service databases (`database: postgres`), Ollama models and host mode, LiteLLM `model_list` and cache, n8n (queue mode, pre-created credentials, workflow import), Activepieces (admin login, queue mode, pre-created connections, flow import), Superset connections, the proxy port, or `devstack swarm` (a separate Docker Swarm on Lima VMs, unrelated to project stacks).
