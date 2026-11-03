# More devstack services: MySQL, MongoDB, Ollama, read replicas and ELK forwarding

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, go test (unit) and go test -tags integration (Docker)

## Problem
Projects that use MySQL, MongoDB or a local LLM can't get those from devstack today, so developers run them by hand. Apps that split reads and writes can't test that against a real replica locally. In `elk`, Logstash only prints events and never sends them to Elasticsearch, so Kibana shows nothing the app shipped through Logstash.

## User stories
- As a developer, I can start MySQL or MongoDB with `devstack up` and get connection details, the same way I get postgres.
- As a developer, I can run postgres or MySQL as one writer plus one read-only reader, so I can test read/write splitting locally.
- As a developer, I can run Ollama with the models I list (for example a chat model, an embedding model and a judge model), so a local RAG, summarisation or evaluation pipeline works offline.
- As a developer, events I send to Logstash show up in Elasticsearch/Kibana and in `devstack logs elk`.

## Acceptance criteria
- AC1: `devstack list` shows `mysql`, `mongodb` and `ollama` with their default version, host ports and description.
- AC2: `devstack up mysql` starts MySQL 8.4 on 127.0.0.1:3306; a client can log in with root / mysql and use the `devstack` database.
- AC3: `devstack up mongodb` starts MongoDB 8 on 127.0.0.1:27017; a client can authenticate with root / mongo.
- AC4: `devstack up ollama` with no config starts Ollama on 127.0.0.1:11434 and pulls `llama3.2`; `up` reports success only after the model is available.
- AC5: With `ollama: models: [a, b, c]` in devstack.yaml, `up` pulls each missing model, shows progress per model, and after success all listed models answer API requests.
- AC6: Model download time does not count toward `--timeout`.
- AC7: A model name that doesn't exist fails `up` with a `devstack:` error naming the model; the Ollama container stays running.
- AC8: Models already downloaded are not downloaded again on a later `up`, and survive `down` (deleted only by `down --volumes`).
- AC9: `replica: true` under `postgres` starts a writer on 5432 and a read-only reader on 5433; a row written to the writer can be read from the reader within a few seconds; writes to the reader are rejected.
- AC10: `replica: true` under `mysql` does the same with writer on 3306 and reader on 3307.
- AC11: The reader's host port can be overridden with the `reader` port key; port preflight checks it like any other port.
- AC12: With replication on, `up` and `status` show a Writer URL and a Reader URL; `up` succeeds only when both are healthy.
- AC13: In the interactive checklist, confirming with `postgres` and/or `mysql` checked asks, for each, "Run <service> with a read replica? [y/N]"; Enter means No.
- AC14: Services named on the command line and services from devstack.yaml without `replica: true` run as a single node, with no prompt.
- AC15: `replica` on any service other than postgres or mysql fails with a config error; `models` on any service other than ollama fails with a config error; an empty `models` list fails with a config error.
- AC16: `devstack env` prints `MYSQL_URL` for mysql (plus `MYSQL_READER_URL` with replication), `DATABASE_READER_URL` for postgres with replication, `MONGODB_URL` for mongodb and `OLLAMA_HOST` for ollama. Existing keys are unchanged.
- AC17: An event sent to Logstash's beats input appears in Elasticsearch (searchable in Kibana) and in `devstack logs elk`.
- AC18: All existing services, ports, credentials and env keys behave as before, apart from AC17.

## Detailed behaviour

### list
Three new rows: `mysql`, `mongodb`, `ollama`. postgres and mysql rows also show the `reader` port (5433 / 3307) with a note that it's used only with replication.

### up: service selection
- Command-line names win, as today, and always start single node.
- devstack.yaml: `replica: true` under postgres or mysql turns on replication. Leaving it out or `replica: false` means single node.
- Checklist: after confirming, for each of postgres and mysql that is checked, ask one yes/no question. Default No. Esc or Ctrl-C at the question cancels `up` the same way it cancels the checklist, and nothing starts.

### up: replication
- Starts the writer, then the reader. The reader copies the writer's data and stays in sync continuously.
- The reader is read-only. Writes to it return the database's normal read-only error.
- Health: `up` waits until the writer is healthy and the reader is connected and replicating. Either one failing to get healthy in time fails `up`, naming the service and which part (writer or reader).
- Both use the same credentials and database.
- Connection details: "Writer URL" and "Reader URL". With replication off, output is the same as today.

### up: ollama
- Order: server becomes healthy, then each missing model is pulled in list order, then connection details are printed.
- Progress: one line per model showing the model name and download progress. When stdout isn't a terminal, print one line when each model starts and one when it finishes.
- Already-present models are skipped without output beyond "ready".
- A failed pull (unknown model, network error) stops `up` with an error naming the model and the reason. Models already pulled stay. The server keeps running.
- Ctrl-C during a pull behaves like Ctrl-C during `up` today: containers stay up and `up` exits with an error.
- Runs on CPU. No GPU flags.
- Connection details: "API" `http://localhost:11434` and "Models" with the list of models.
- Removing a model from the list doesn't delete it from the volume.

### ELK
- Logstash's default pipeline keeps its beats input on 5044, and sends every event both to Elasticsearch (as the `elastic` user with the configured password) and to stdout.
- Events land in Logstash's default index/data stream, so Kibana can find them without extra setup beyond creating a data view.
- Running stacks keep the old pipeline until `down` and `up`.

### status
Same as today. A replicated service shows one state: the worse of writer and reader (`unhealthy` if either is unhealthy, `starting` if either is still starting). Its details show Writer and Reader URLs. Ollama shows its model list.

### env
| Service | Keys |
|---|---|
| postgres | `DATABASE_URL` (writer); plus `DATABASE_READER_URL` with replication |
| mysql | `MYSQL_URL` (writer); plus `MYSQL_READER_URL` with replication |
| mongodb | `MONGODB_URL` |
| ollama | `OLLAMA_HOST` |

### logs
`devstack logs postgres` / `mysql` with replication shows both the writer and the reader logs, each line prefixed with its container.

### Error states
All follow the existing rules: a `devstack:` message and exit status 1. Config errors happen before anything starts.

## Access and permissions
Local single-user CLI, the same as today. No new access rules. Every new host port binds to 127.0.0.1 only.

## Business rules
- mysql: version 8.4, port `mysql` 3306, `reader` 3307, credentials `user`=root, `password`=mysql, `database`=devstack. Data kept across `down`.
- mongodb: version 8, port `mongodb` 27017, credentials `user`=root, `password`=mongo. Data kept across `down`.
- ollama: a pinned recent stable version, port `api` 11434, no credentials, `models` defaults to `[llama3.2]`. Models kept across `down`.
- postgres: new port key `reader`, default 5433.
- `replica`: boolean, postgres and mysql only, default false.
- `models`: a non-empty list of non-empty model names, ollama only. Duplicates are pulled once.
- Port and credential overrides, version overrides and the "changes need down/up" rule work for the new services just as they do for existing ones.
- Turning replication on or off for a running service only takes effect after `down` and `up`. Turning it off and back on may need `down --volumes`, because the reader's data can be stale.
- Credential overrides take effect only when the data volume is first created, as today.

## Scope
- In scope: mysql, mongodb and ollama catalog services; optional writer+reader replication for postgres and mysql; checklist replica prompt; `replica` and `models` config keys; Logstash forwarding to Elasticsearch and stdout; README updates.
- Out of scope: NVIDIA/GPU support; more than one reader; failover or promoting the reader; MongoDB replica sets or sharding; choosing models in the checklist; deleting models; a CLI flag for replication.
- Must stay unchanged: existing services' default versions, ports, credentials, env keys and single-node behaviour; all commands and their flags; project isolation (no command touches another project's stack).
