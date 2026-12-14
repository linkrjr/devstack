# devstack: LiteLLM AI gateway service

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, go test (unit) and go test -tags integration (Docker); LiteLLM proxy image ghcr.io/berriai/litellm:v1.113.4

## Problem
devstack can run Ollama, but apps then talk to Ollama's own API, and switching to a cloud model (Anthropic, OpenAI, Azure) means changing code and handling keys by hand. A LiteLLM gateway gives a project one OpenAI-compatible endpoint for local Ollama models and cloud models alike, so apps written against the OpenAI SDK work unchanged, with cloud API keys kept out of devstack's config and container labels.

## User stories
- As a developer, I can add `litellm` to my stack and get one OpenAI-compatible endpoint and key that my app uses through `OPENAI_BASE_URL` and `OPENAI_API_KEY`.
- As a developer running Ollama (in a container or on the host), I can call every Ollama model through LiteLLM without listing them myself, including models I pull later.
- As a developer, I can add cloud models to LiteLLM in `devstack.yaml` by naming the environment variable that holds the API key, so the key itself is never written to a file or a container label.
- As a developer, I can keep LiteLLM's models, keys and admin UI in the project's PostgreSQL.
- As a developer, I can turn on response caching in the project's Redis, and see LLM calls as traces in Grafana when lgtm runs.

## Acceptance criteria

Service
- AC1: `devstack list` shows `litellm` with version `v1.113.4`, no host ports, the proxy hostname `litellm` and a description.
- AC2: `devstack up litellm` starts one container from `ghcr.io/berriai/litellm:v1.113.4`, served only through the proxy at `http://litellm.<project>.localhost` (plus the proxy port when it is not 80), and `up` waits until LiteLLM's health endpoint answers.
- AC3: litellm has the credentials `master_key` (default `sk-devstack`), `user` (default `admin`) and `password` (default `admin`), each overridable under `credentials`. A `master_key` that does not start with `sk-` fails config validation.
- AC4: A request to `<url>/v1/chat/completions` without the master key is rejected; with `Authorization: Bearer <master_key>` it is accepted.
- AC5: `devstack env` prints `LITELLM_URL=<url>`, `OPENAI_BASE_URL=<url>/v1` and `OPENAI_API_KEY=<master_key>`.
- AC6: `devstack project compose` includes the same three keys, with URLs using the proxy hostname on port 80, and an `app` container started from it can list models with them.
- AC7: `up` and `status` print the API URL, the OpenAI base URL, the master key and the routed model names; in postgres mode also the admin UI URL with `user` / `password`; with `cache: true` that responses are cached in Redis; with lgtm, that traces go to lgtm.

Ollama routing
- AC8: When `ollama` (container, or `host: true`) is in the stack at the time the litellm container is created, LiteLLM routes `ollama/<model>` for any model to that Ollama, and routes each name in Ollama's `models` under its bare name (for example `llama3.2`).
- AC9: A container Ollama is reached at its stack-network name and port; a host Ollama is reached at `http://host.docker.internal:<api port>`.
- AC10: With routing to Ollama, a chat completion for `ollama/<model>` and for the bare name of a model in `models` both return an answer from Ollama. A model pulled after litellm started (for example with `devstack ollama pull`) is answered through `ollama/<model>` without restarting litellm.
- AC11: A request for `ollama/<model>` that Ollama does not have returns an error from LiteLLM that names the model.
- AC12: When litellm is created with no Ollama in the stack and no `model_list` entries, it starts and becomes healthy, and `up` prints one note saying litellm has no models and naming both ways to add them (add `ollama` to the stack, or `model_list` in devstack.yaml).

Database
- AC13: By default litellm runs with no database: no data volume, nothing kept across `down`, and no admin UI.
- AC14: `database: postgres` (or the checklist row `( ) use the PostgreSQL database`) runs litellm on its own `litellm` database in the project's postgres, also checking `postgres` in the checklist as keycloak/openfga/nocodb/superset do. Its models and keys survive `down` and `up`, and the admin UI at `<url>/ui` accepts `user` / `password`.

Model sync (postgres mode only)
- AC15: Every `up` that ends with litellm running in postgres mode and the project's Ollama reachable adds to LiteLLM, under its bare name, each model Ollama has that LiteLLM has no model of that exact name for, and prints `litellm: added model "<name>"` per model. It prints nothing when it adds none.
- AC16: A successful `devstack ollama pull` does the same sync when litellm is running in postgres mode, after all pulls finish. When litellm is not running or has no database, `ollama pull` behaves exactly as before.
- AC17: The sync never edits or deletes a LiteLLM model, including models added in the admin UI and models no longer in Ollama.
- AC18: The sync runs whether or not that `up` started litellm or ollama, and also when ollama joined the stack after litellm was created; the added routes point to the Ollama as it runs at sync time (container or host).
- AC19: If the sync cannot add a model, the command exits 1 with a `devstack:` message naming the model and the reason; containers keep running and a later `up` tries again.

Cloud models: model_list
- AC20: `litellm: model_list:` accepts a list of entries with `name` and `model` (required) and `api_key_env` and `api_base` (optional). Each entry is routed under `name` to `model`, using `api_base` when given.
- AC21: For an entry with `api_key_env`, LiteLLM gets the value of that variable from the environment `devstack up` runs in. The value never appears in the `devstack.settings` label, in `devstack.yaml` written by `config create`, or in the output of `up`, `status` or `env`.
- AC22: When `up` will create the litellm container and a variable named by `api_key_env` is unset or empty, `up` fails before anything starts with a `devstack:` message naming the variable and the entry. When litellm is already running, `up` leaves it alone and does not check.
- AC23: Validation fails before anything starts, naming the problem, for: an empty `model_list`; a missing or empty `name` or `model`; a `name` used twice; a `name` starting with `ollama/`; a `name` equal to a model in Ollama's `models` when ollama is in the stack; an `api_key_env` that is not a valid variable name (letters, digits and underscores, not starting with a digit); an `api_base` that is not an `http://` or `https://` URL; any other key in an entry; `model_list` on any service other than litellm.

Cache and traces
- AC24: `cache: true` makes LiteLLM cache responses in the project's `redis`: a repeated identical request is answered from Redis. Default is `false`. `cache` on any other service fails config validation.
- AC25: `cache: true` with no `redis` in the services being started or already running fails before anything starts, naming `redis`.
- AC26: When `lgtm` is in the stack at the time the litellm container is created, each LLM call through LiteLLM is sent to lgtm as an OpenTelemetry trace that shows up in Grafana's Tempo data source. Without lgtm no telemetry is sent.

Checklist and config
- AC27: Checking `litellm` in the checklist shows, right under it, `(x) no database` and `( ) use the PostgreSQL database` (exactly one picked), and `[ ] cache responses in Redis`. Ticking the cache row also checks `redis` unless it is already checked or running. Unchecking `litellm` hides the rows and clears their ticks. There is no row for Ollama.
- AC28: `devstack config create` writes `database: postgres` and `cache: true` for litellm when it runs with them, and its `model_list` entries with `name`, `model`, `api_key_env` and `api_base` as configured, never a key value. `down` then `up` with that file starts litellm with the same settings.

Unchanged
- AC29: Every existing command, flag, devstack.yaml key, default port, credential, env key and checklist row behaves as before. Ollama's `models` key keeps its meaning (models to pull), and `ollama ls` output is unchanged.

## Detailed behaviour

### devstack.yaml
```yaml
services:
  ollama:
    models: [llama3.2]
  litellm:
    database: postgres       # optional; default: no database
    cache: true              # optional; needs redis
    credentials:
      master_key: sk-my-key  # optional
    model_list:              # optional
      - name: claude
        model: anthropic/claude-sonnet-5-5
        api_key_env: ANTHROPIC_API_KEY
      - name: gpt
        model: openai/gpt-5
        api_key_env: OPENAI_API_KEY
      - name: local-lmstudio
        model: openai/qwen3
        api_base: http://host.docker.internal:1234/v1
  postgres:
  redis:
```

### up
- Order: the existing checks, then the litellm `api_key_env` check (only when litellm's container will be created), then the existing steps; the LiteLLM model sync runs after Ollama model pulls.
- LiteLLM's configuration is built by devstack when the container is created, from: the Ollama mode and `models` at that moment, `model_list`, `cache`, and whether lgtm is in the stack. Like every other service, a running litellm is not recreated by `up`; after changing any of these, or adding ollama or lgtm, run `devstack down` and `devstack up` (in postgres mode the sync covers new Ollama models without that).
- The first start in postgres mode creates LiteLLM's tables and can take a minute or more; the timeout message suggests a longer `--timeout` as for nocodb and superset.
- An API key set in the environment is only read when litellm's container is created. Changing it later needs `down` and `up`. The value is in the container's environment, so `docker inspect` shows it, as for any container env.

### status / env / project compose
- `status` shows `litellm` with its state and the connection details from AC7. The model list is the routed bare names and `model_list` names; it does not ask LiteLLM, so models added in the UI are not listed.
- `env` and `project compose` per AC5 and AC6.

### Sync output
```
litellm: added model "llama3.2"
litellm: added model "qwen3"
```

### Errors (all exit 1 with `devstack:`)
- Unset key variable: names the variable and the `model_list` entry name, and says to export it before `devstack up`.
- Cache without redis: names `redis` and the `cache` key.
- Validation errors per AC3 and AC23.
- Sync failure per AC19.
- Health timeout: names litellm, suggests `devstack logs litellm` and a longer `--timeout`.

## Access and permissions
Local single-user CLI; anyone who can run devstack and reach Docker can use everything. The LiteLLM API needs the master key; the admin UI needs `user` / `password`. No new permissions.

## Business rules
- `master_key` must start with `sk-`. Defaults: `sk-devstack`, `admin`, `admin`.
- `database`: `none` (default) or `postgres`. `cache`: boolean, default false, litellm only, needs redis. `model_list`: litellm only; rules in AC23.
- Ollama routing is automatic when ollama is in the stack at litellm's creation; no key turns it on or off.
- Exact Ollama routes use the bare model name; the wildcard uses `ollama/<model>`.
- Sync: postgres mode only, add-only, matched by exact name.
- API key values are read from the environment only, never stored by devstack.

## Scope
- In scope: the `litellm` catalog service; credentials; env keys; Ollama wildcard and per-model routes (container and host Ollama); the `database` choice (none, postgres) with admin UI; the add-only model sync on `up` and `ollama pull`; `model_list` with `api_key_env` and `api_base`; `cache` with Redis and its checklist row; automatic lgtm traces; `config create` and `project compose` support; README section; unit and integration tests.
- Out of scope: `devstack litellm` subcommands (listing models, creating keys); managing virtual keys, teams or budgets through devstack; SSO for the admin UI; other integrations (Langfuse, floci Bedrock); GPU; passing API key values in devstack.yaml; removing models from LiteLLM.
- Must stay unchanged: all existing commands, flags, devstack.yaml keys and validation, defaults, env keys and checklist rows; Ollama `models` meaning and `ollama ls` / `ollama pull` output when litellm is not in postgres mode; `down` behaviour.
