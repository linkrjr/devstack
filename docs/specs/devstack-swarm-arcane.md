# devstack: Arcane on the local Swarm cluster

Type: FEATURE
Tech stack: Go 1.26 CLI (devstack), driving the `limactl` (Lima 1.0+) and `docker` CLIs; go test (unit), go test -tags swarm (integration, boots real VMs)

## Problem
`devstack swarm create` builds a working Swarm, but the only way to see and manage it is the `docker` CLI. Arcane (https://getarcane.app/) is a web UI for Docker and Swarm. Having it ready on every cluster, behind devstack's own proxy, gives a visual view of nodes, stacks, services, containers and logs with no manual setup.

## User stories
- As a developer, I run `devstack swarm create` and open `http://arcane.swarm.localhost` to manage the cluster in Arcane, signed in with a login devstack shows me.
- As a developer, I see every node's containers and images in Arcane, not just the first manager's.
- As a developer who doesn't want Arcane, I run `devstack swarm create --no-arcane` and get today's plain cluster.

## Acceptance criteria
- AC1: After `devstack swarm create` with no flags, `http://arcane.swarm.localhost` (on the devstack proxy port) and `http://127.0.0.1:3552` both serve the Arcane sign-in page from the Mac, and signing in with username `arcane` and the password devstack printed succeeds without being asked to change it.
- AC2: After create, Arcane runs as a plain container on `devstack-swarm-manager-1` (not a Swarm service: `docker --context devstack-swarm service ls` lists no Arcane service), and every other node runs an Arcane agent that shows as connected in Arcane, with no clicks in the Arcane UI.
- AC3: In Arcane, the Swarm view lists every node of the cluster, and each node's containers can be listed.
- AC4: `devstack swarm create --no-arcane` creates the cluster exactly as before this feature: no Arcane container or agent on any node, nothing on port 3552, no proxy route, and no saved password; every existing swarm acceptance criterion still holds.
- AC5: The admin password is random per cluster, meets Arcane's password policy, is saved in devstack's config directory readable only by the user, and is printed by `swarm create` and `swarm status`.
- AC6: `swarm status` shows the Arcane URLs (proxy and direct), the username and the password, and an Arcane column per node with one of `manager`, `manager down`, `agent connected`, `agent down` or `none`. On a `--no-arcane` cluster it shows no Arcane lines and no Arcane column.
- AC7: With local Docker running, `swarm create` and `swarm start` start the devstack proxy if it isn't running and add the `arcane.swarm.localhost` route. Without local Docker, they still succeed, print a `devstack: warning:` naming `http://127.0.0.1:3552`, and the route is added by a later `swarm create` or `swarm start` once Docker runs.
- AC8: While a cluster with Arcane exists, `devstack down` in any project leaves the devstack proxy running and `http://arcane.swarm.localhost` working, even when no other project has routes.
- AC9: `swarm delete` removes the Arcane route, removes the devstack proxy if no project still needs it, and deletes the saved password; it still exits 0 without asking.
- AC10: Re-running `swarm create` on a cluster created with Arcane sets up whatever Arcane part is missing (the manager container, any agent, the proxy route) and ends with AC1–AC3 true. A node VM recreated by a re-run gets its agent and it connects.
- AC11: If `devstack-swarm-manager-1` is recreated by a re-run, Arcane is set up again with the same saved password, and every agent re-enrolls and shows connected.
- AC12: Re-running `swarm create` with `--no-arcane` on a cluster built with Arcane, or without it on a cluster built with `--no-arcane`, fails with exit 1, names the existing and requested choice, suggests `devstack swarm delete`, and changes no VM.
- AC13: If Arcane setup fails during create (image pull fails, Arcane doesn't answer, an agent can't enroll), create exits 1 with a `devstack:` message naming the node and the step that failed and suggesting `devstack swarm create` to finish; the Swarm nodes are left `Ready` and usable.
- AC14: After `swarm stop` then `swarm start`, Arcane and every agent come back on their own; `swarm start` waits within `--timeout` until Arcane answers and every agent is connected, else exits 1 naming what isn't up and suggesting `devstack swarm status`. Arcane's data (users, settings) survives the stop and start.
- AC15: `devstack up`, `down`, `status`, `env`, `logs`, `list`, `config create`, `ollama` and `project compose` behave as before, apart from AC8 (the proxy stays up for Arcane), and never create, stop or read swarm VMs.

## Detailed behaviour
**create (new cluster).** After the Swarm is formed and every node is `Ready`, devstack, unless `--no-arcane` is given:
1. Generates a random admin password and saves it.
2. Starts the Arcane manager container on manager-1 from the `:latest` image, with a restart policy, the node's Docker socket, a data volume, and the `arcane` admin created with the saved password (no forced change on first sign-in). Arcane listens on port 3552, which manager-1 forwards to `127.0.0.1:3552` like any published port.
3. Waits until Arcane answers, then enrolls an Arcane agent on every other node (other managers and all workers) from the `:latest` agent image, with a restart policy, the node's Docker socket and a data volume. Enrollment is automatic; nothing has to be clicked in the UI.
4. Waits within `--timeout` until every agent is connected.
5. Adds the `arcane.swarm.localhost` route to the devstack proxy on the Mac (starting the proxy if needed; see AC7 for no local Docker).
6. Records that the cluster was built with Arcane, alongside the node counts.
7. Prints the status, including the Arcane URLs and login.

Steps 2-4 wait within the same `--timeout` as the node wait. A failure at any step follows AC13.

**create (re-run).** The existing order still applies: counts differ → fail; any VM stopped → fail; then the Arcane choice differs → fail (AC12). Otherwise devstack repairs the nodes as today, then repairs Arcane (AC10, AC11). A healthy cluster whose Arcane parts are all present prints the status and exits 0, creating nothing.

**start.** Starts the VMs as today, waits for nodes `Ready`, then for Arcane and every agent (AC14), then adds the proxy route if it's missing (AC7).

**stop.** Unchanged. Arcane and the agents stop with their VMs; the proxy route stays.

**status.** Adds the Arcane lines and per-node column (AC6). Manager-1's row shows `manager` when Arcane answers and `manager down` when it doesn't (the URLs are still shown). Other rows show `agent connected`, `agent down` (set up but not connected) or `none` (not set up, e.g. the VM is missing).

**delete.** Removes the VMs and context as today, then the proxy route, the proxy itself if no project needs it, and the saved password (AC9). With no local Docker running, the route goes with the next proxy sync; delete still exits 0.

**Errors.** Exit 1 and a `devstack:` prefix, naming the node and step, with the last message from Docker or Arcane, as the existing swarm errors do.

## Access and permissions
Single-user, local only. Arcane is reachable only from the Mac (loopback). The admin password file is readable by the user only. Anyone signed in to the Mac as that user can read the password, as with the docker context.

## Business rules
- Arcane is on by default; `--no-arcane` turns it off for the cluster's lifetime. The choice is recorded at create.
- Manager and agent images: `:latest` at the time each is first pulled on a node; devstack does not upgrade a running Arcane.
- Arcane's port is fixed at 3552; the proxy hostname is fixed at `arcane.swarm.localhost`. The proxy port is the devstack proxy's configured port (default 80); the printed URL includes it when it isn't 80.
- No host-port clash check for 3552, as for other Swarm-published ports.
- The password is generated once per cluster and reused if manager-1 is recreated; it is deleted with the cluster.

## Scope
- In scope: Arcane manager on manager-1, agents on every other node, automatic enrollment, the `arcane.swarm.localhost` route on the existing devstack proxy, the `--no-arcane` flag, status/create/start/delete changes above, unit tests with fake runners and `swarm`-tagged VM tests.
- Out of scope: TLS, SSO, a socket proxy in front of Docker, a custom Arcane port or hostname, pinning or upgrading the Arcane version, routing the user's own Swarm services through the devstack proxy, Arcane for devstack's non-swarm project stacks.
- Must stay unchanged: everything in the devstack swarm on Lima spec for a `--no-arcane` cluster; the current docker context is never changed; `devstack-swarm` context behaviour; non-swarm devstack commands (except AC8).
