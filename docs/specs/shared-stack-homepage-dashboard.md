# devstack: shared stack with a Homepage dashboard

Type: FEATURE
Tech stack: Go 1.26 CLI, Docker Compose v2.21+, Traefik v3, Homepage (gethomepage/homepage), go test (unit) and go test -tags integration (Docker)

## Problem
Each project's services are printed once by `up` and `status`, and then live only in the terminal. With several projects running, there is no single place to see which stacks and services are up and to open their web UIs. The Traefik dashboard at `http://traefik.localhost` lists routes, not services, and shows nothing for services without a hostname (postgres, redis, kafka).

## User stories
- As a developer, I open one URL and see every running devstack project, with each of its services, its state and a link to its web UI.
- As a developer, the dashboard follows `up` and `down` in any project without my editing anything.
- As a developer upgrading devstack, my running proxy is replaced without manual cleanup.

## Decisions
- The shared Compose project `devstack-proxy` is renamed `devstack-shared`. It holds the services every project uses: `traefik` (container `devstack-proxy`, unchanged) and the new `homepage` (container `devstack-home`). Container names keep their role; the project name reflects that the project is shared.
- Homepage is served only through the proxy at `http://home.localhost` (plus the proxy port when it is not 80). It publishes no host port.
- Homepage finds services from Docker container labels (its Docker autodiscovery). It reaches Docker only through the `docker-filter` service, which mounts the socket read-only and passes on only devstack's containers. See Findings. devstack writes no per-service dashboard config.
- The shared project runs while any devstack project has containers, running or not, whether or not they have hostnames. Today it runs only while a project has a routed container. So a stack with only postgres now also starts Traefik and Homepage.
- Dashboard shows links and container state only: no Homepage service widgets (Grafana, Forgejo and the like), and Homepage joins no project networks. Widgets are a follow-up (see Scope).
- One Homepage group per project, named after the project's hostname label (`<project>` in `<service>.<project>.localhost`).
- One dashboard entry per long-running container. One-shot containers (such as `superset-init`) get no entry. A container with routes links to its first route. A container without routes has no link, and its description names its host ports.
- Homepage's config files are written by devstack to `~/.config/devstack/homepage/` and mounted into the container. devstack rewrites them on each sync. They are devstack's files, not the user's.
- The old `devstack-proxy` Compose project is removed once, automatically, by the first sync that finds it.
- Homepage image: `ghcr.io/gethomepage/homepage`, pinned to the latest stable release when this is built, recorded in the catalog like the Traefik image.

## Acceptance criteria

Shared project
- AC1: After `devstack up` in any project, `docker compose ls` shows a `devstack-shared` project with the services `traefik` (container `devstack-proxy`) and `homepage` (container `devstack-home`), and no `devstack-proxy` project.
- AC2: `devstack up postgres` in a project with no other services starts the shared project. Before this change it started nothing shared.
- AC3: `devstack down` in the last project with containers removes the shared project. `down` in one project while another still has containers leaves it running.
- AC4: The proxy port check of `up` (from `~/.config/devstack/config.yaml`, `proxy: {port: N}`) now applies to every `up` that starts the shared project, including stacks with no hostnames, with the same error message as today.
- AC5: Every existing proxy behaviour is unchanged: hostnames, the Traefik dashboard at `http://traefik.localhost`, project network aliases, the Arcane route, port changes recreating the proxy.

Migration
- AC6: With a `devstack-proxy` Compose project running (created by an older devstack), the next `up` in any project removes it and starts `devstack-shared` without a name or port conflict, and without user action. Hostnames of other projects are briefly interrupted, as when the proxy port changes.
- AC7: With no `devstack-proxy` project present, the migration does nothing and costs one `docker compose ls`-style check or less per sync.

Dashboard
- AC8: `http://home.localhost` (plus the proxy port when it is not 80) shows the Homepage dashboard titled `devstack`. Requests for that host are accepted (Homepage's allowed hosts include it with and without the proxy port).
- AC9: For each project with containers, the dashboard shows a group named after the project's hostname label, holding one entry per long-running container of that project.
- AC10: Each entry shows the service name (the container's name when a service has several containers, such as `elasticsearch`, `kibana` and `logstash` for `elk`, or the writer and reader of a replicated postgres), the catalog description, and an icon.
- AC11: An entry for a container with routes links to `http://<sub>.<project>.localhost` of its first route (plus the proxy port when it is not 80). `openfga` links to its HTTP route, not gRPC.
- AC12: An entry for a container without routes has no link and its description ends with its host endpoints, e.g. `127.0.0.1:5432`.
- AC13: Each entry shows the container's state as reported by Docker (running, exited, unhealthy).
- AC14: A service started by `up` appears within a few seconds without reloading devstack, and disappears after `down`, without a Homepage restart.
- AC15: Entries show no credentials. (Credentials stay in the `devstack.settings` label as today.)
- AC16: Only devstack's containers appear: containers of other tools carrying `homepage.*` labels are not shown.

Output
- AC17: `up` and `status` print `Dashboard: http://home.localhost` (plus the proxy port when it is not 80) after the connection details.
- AC18: `devstack list` output is unchanged.

Docs
- AC19: README's "Proxy hostnames" section describes the shared project, the dashboard URL, the new "runs while any project has containers" rule and the migration. References to the `devstack-proxy` Compose project in README, `docs/specs/floci-clouds-and-proxy.md` and the tests are updated. `intent/` files are history and stay.

## Detailed behaviour

### Labels on project containers
Added next to the existing labels when `up` creates a container (`internal/stack/definition.go`):
```
homepage.group=<project label>
homepage.name=<service, or container name when the service has several>
homepage.icon=<catalog icon>
homepage.href=http://<sub>.<project>.localhost[:port]   # routed containers only
homepage.description=<catalog description>[ · 127.0.0.1:<port>, ...]
```
- `href` and host ports are fixed when the container is created. After a proxy port change, links stay on the old port until `devstack down` and `devstack up`, as for floci and forgejo URLs today.
- Containers created by an older devstack have no `homepage.*` labels and do not appear until recreated. The group still exists once one of its containers has labels.

### Catalog
- Each catalog service gets an `Icon` (a Homepage dashboard-icons name such as `postgres.png`, or a `si-` Simple Icons name when dashboard-icons has none). A missing icon falls back to a generic one; a unit test fails for any service without an icon.

### Shared Compose file
- `proxyDefinition` becomes the shared definition, with the `homepage` service:
  - image pinned in code; `container_name: devstack-home`;
  - no Docker socket mount; `~/.config/devstack/homepage` mounted at `/app/config`; Docker access goes through `docker-filter` (see Findings);
  - `HOMEPAGE_ALLOWED_HOSTS=home.localhost,home.localhost:<port>`;
  - labels `devstack.service=home` and Traefik router labels for `Host(\`home.localhost\`)` on the `web` entrypoint, port 3000.
- Homepage config written by devstack: `settings.yaml` (title `devstack`, groups laid out as rows), `docker.yaml` (one server `devstack` at `docker-filter:2375`), and empty `services.yaml`, `bookmarks.yaml` and `widgets.yaml`.
- Homepage's Docker discovery is limited to devstack's containers (AC16) by the `docker-filter` service, which filters on `devstack.service`. See Findings.

### Sync
- `SyncProxy` becomes `SyncShared`, keeping its steps (start or recreate on a new port, attach Traefik to project networks, detach from others, remove when unneeded) and adding:
  1. the migration (AC6) before `compose up`;
  2. writing the Homepage config files before `compose up`;
  3. the "needed" rule of AC2/AC3: any container with a `devstack.service` label outside the shared project. Network attachment still uses only projects with routed containers.
- Called from the same places as today (`up`, `down`, the Arcane route).

### Errors (all exit 1 with `devstack:`)
- Cannot write the Homepage config: names the folder and the OS error.
- Cannot remove the old `devstack-proxy` project: names it and suggests `docker compose -p devstack-proxy down`.
- Existing proxy errors keep their wording, with "devstack proxy" unchanged.

## Access and permissions
Local single-user CLI. The dashboard has no login and is reachable by anything that can reach the proxy on loopback, like every other devstack hostname. The Docker socket is mounted read-only in the `traefik` and `docker-filter` containers only; Homepage has no socket access (see Findings).

## Business rules
- Shared project name `devstack-shared`; containers `devstack-proxy` and `devstack-home`; dashboard host `home.localhost`.
- One group per project label; one entry per long-running container; link to the first route only.
- No credentials on the dashboard; no widgets.

## Risks
- Stacks without hostnames now need the proxy port (AC4). Someone running only databases with port 80 taken will see `up` fail where it used to succeed; the error already says how to move the port.
- Two folders with the same name can both run services without hostnames; their dashboard groups merge. Accepted.

## Scope
- In scope: the rename and migration; the `homepage` service in the shared project; container labels and catalog icons; the new "needed" rule; dashboard URL in `up` and `status`; README and spec updates; unit tests for the Compose definition, labels, icons and the needed rule; an integration test for AC1, AC2, AC3, AC6, AC9 and AC14.
- Out of scope: Homepage service widgets and joining project networks for them; Homepage bookmarks, search or custom layout from `devstack.yaml`; a setting to turn the dashboard off; showing the swarm's Arcane on the dashboard; showing credentials.
- Must stay unchanged: all commands, flags, `devstack.yaml` keys, env keys, checklist, `devstack list` output, hostnames and the Traefik dashboard.

## Findings that shaped the build
- **AC16, filtering Homepage's discovery (checked against `ghcr.io/gethomepage/homepage:v2.11.1`).** Homepage has no label filter: it calls Docker's container list with `all=true` and takes every container with `homepage.*` labels. `homepage.instance.<name>.*` labels and `instanceName` only add overrides, they do not exclude plain `homepage.*` labels. So Homepage does not mount the Docker socket. It talks to a third service in the shared project, `docker-filter` (container `devstack-home-filter`, `nginx:1.29-alpine`), which mounts the socket read-only and listens on 2375 inside the shared network. Homepage's `docker.yaml` points its one server, `devstack`, at `docker-filter:2375`. The filter answers only `GET /containers/json`, rewritten to `filters={"label":["devstack.service"], ...}` (Homepage's own `health` filters, used for container state, are merged in, not dropped), and `GET /containers/<id>/json`. Everything else is 403. Its config, `docker-filter.conf`, is written next to Homepage's files and rewritten on each sync.
- **AC1 reads "services `traefik` and `homepage`".** The shared project now has a third service, `docker-filter`, for the reason above.
- **Layout rows need group names.** Homepage lays out only the groups named in `settings.yaml`'s `layout`, so devstack lists the groups of the `homepage.group` labels it finds on each sync (one `style: row` each). A group missing from the layout still shows, in the default column style.
