# devstack: local Docker Swarm cluster on Lima VMs

Type: FEATURE
Tech stack: Go 1.26 CLI (devstack), driving the `limactl` (Lima 1.0+) and `docker` CLIs; go test (unit), go test -tags swarm (integration, boots real VMs)

## Problem
Developers who deploy to Docker Swarm have no local multi-node cluster to try stacks, overlay networks, placement rules and rolling updates on. Docker Desktop, OrbStack and Colima each give a single node, and building a cluster by hand from VMs takes many manual steps (VMs, networking, Docker install, init, join tokens, contexts).

## User stories
- As a developer, I can create a local Swarm with one command so that I can deploy and test stacks across several nodes.
- As a developer, I can choose how many managers and workers there are, and how big each VM is.
- As a developer, I can stop the cluster to free memory and start it again later with my services intact.
- As a developer, I can see each node's state, and delete the whole cluster when I'm done.
- As a developer, I can reach the cluster from my Mac with a docker context, and reach ports my services publish on localhost.

## Acceptance criteria
- AC1: `devstack swarm create` with no flags creates three VMs (`devstack-swarm-manager-1`, `devstack-swarm-worker-1`, `devstack-swarm-worker-2`), and `docker --context devstack-swarm node ls` then lists 3 nodes, all `Ready`, with exactly one manager (`Leader`).
- AC2: `devstack swarm create --managers 3 --workers 0` creates three manager nodes, all `Ready`, one `Leader` and two `Reachable`.
- AC3: `--managers` other than 1, 3 or 5, `--workers` outside 0-5, `--cpus` below 1, `--memory` below 1GiB or `--disk` below 10GiB fails with exit 1 and a `devstack:` message naming the flag and its allowed values, and no VM is created.
- AC4: After create, a docker context named `devstack-swarm` exists and points at the first manager; the current docker context is the same as before create.
- AC5: A service deployed with `docker --context devstack-swarm service create --publish 8080:80 --replicas 3 nginx` answers on `http://127.0.0.1:8080` from the Mac, and its tasks run on more than one node.
- AC6: Running `swarm create` again on a healthy cluster creates nothing, prints the status and exits 0.
- AC7: If a node VM is missing (deleted by hand, or an earlier create failed partway), `swarm create` creates only the missing VMs, joins them with their original role, and ends with every node `Ready`.
- AC8: `swarm create` with `--managers` or `--workers` different from the existing cluster fails with exit 1, names the existing and requested counts, suggests `devstack swarm delete`, and changes no VM.
- AC9: `swarm create` when any node VM is stopped fails with exit 1, names the stopped nodes, suggests `devstack swarm start`, and changes no VM.
- AC10: `devstack swarm stop` stops every node VM. `devstack swarm start` then starts them all, waits until every node is `Ready`, and a service deployed before the stop is running again with its replicas.
- AC11: `swarm stop` on an already-stopped cluster, and `swarm stop`, `swarm status` and `swarm delete` with no cluster, exit 0; with no cluster each prints `no swarm cluster`.
- AC12: `swarm start` with no cluster fails with exit 1 and suggests `devstack swarm create`. With some node VMs missing, it starts the existing ones, then fails naming the missing nodes and suggests `devstack swarm create`.
- AC13: `devstack swarm delete` on a running or stopped cluster removes every `devstack-swarm-*` VM and the `devstack-swarm` docker context without asking, and exits 0.
- AC14: `devstack swarm status` prints one row per expected node with its name, role, VM state (`running`, `stopped` or `missing`), Swarm state (`ready`, `down` or `not joined`), CPUs and memory, plus the context name.
- AC15: Without `limactl` on the PATH, or with Lima older than 1.0, every `swarm` command fails with exit 1 and a message that includes `brew install lima` (or `brew upgrade lima`), before doing anything.
- AC16: If nodes are not all `Ready` within `--timeout` (create and start, default 10m), the command fails with exit 1 naming the nodes that are not ready and suggesting `devstack swarm status`; VMs are left as they are.
- AC17: `devstack up`, `down`, `status`, `env`, `logs`, `list`, `config create`, `ollama` and `project compose` behave exactly as before, and never create, stop or read swarm VMs.

## Detailed behaviour

### Commands
| Command | What it does |
|---|---|
| `devstack swarm create [--managers 1] [--workers 2] [--cpus 2] [--memory 2GiB] [--disk 20GiB] [--timeout 10m]` | Creates the VMs, installs Docker, forms the Swarm, adds the docker context, prints status. |
| `devstack swarm start [--timeout 10m]` | Starts stopped node VMs and waits for all nodes to be Ready. |
| `devstack swarm stop` | Stops every node VM, keeping their disks. |
| `devstack swarm status` | Prints each node's state. |
| `devstack swarm delete` | Deletes every node VM and the docker context. |

All `swarm` commands work from any folder; the cluster is not tied to a project.

### create
1. Check that `limactl` is present and at least 1.0. Validate the flags. Nothing is created if either fails.
2. Look at the existing `devstack-swarm-*` VMs:
   - None: build a new cluster (below).
   - Counts differ from the flags: fail (AC8).
   - Any VM stopped: fail (AC9).
   - All present, running and every node Ready: print status, exit 0 (AC6). Size flags are ignored for VMs that already exist.
   - Some missing, or present but not joined: create the missing VMs and join every unjoined node (AC7).
3. Building: create and boot the VMs (Ubuntu 24.04, rootful Docker Engine at the version devstack pins, all on Lima's user-v2 network so nodes reach each other), initialise the Swarm on `devstack-swarm-manager-1`, join the other managers as managers and the workers as workers, then add the `devstack-swarm` docker context. If the context already exists it is replaced.
4. Wait until every node is Ready, limited by `--timeout`. Downloading the Ubuntu image on first use does not count toward the timeout.
5. Print status, then how to use the cluster, e.g. `docker --context devstack-swarm node ls`, and that published ports are on `127.0.0.1`.

Progress is printed one line per step per node (`creating devstack-swarm-worker-1`, `joined devstack-swarm-worker-1 as worker`, ...). Ctrl-C stops the command and leaves the VMs as they are; re-running `create` finishes the job.

### start
Starts every stopped node VM (managers first), waits until every node is Ready within `--timeout`, then prints status. A running cluster just prints status. See AC12 for no cluster and missing nodes.

### stop
Stops every node VM, workers first, managers last. Swarm membership, services, volumes and images inside the VMs are kept. The docker context stays; using it while stopped fails with Docker's own connection error.

### status
A table with one row per node the cluster should have (from the VMs that exist and the counts they were created with): NAME, ROLE, VM, SWARM, CPUS, MEMORY. Then a `context: devstack-swarm` line. A missing VM shows `missing` and `not joined`. Swarm state comes from a running manager; if no manager is running, every SWARM cell is `down`.

### delete
Deletes every `devstack-swarm-*` VM (running or stopped), including their disks, and removes the `devstack-swarm` context. If the current docker context was `devstack-swarm`, it is switched back to `default`.

### Ports
Only `devstack-swarm-manager-1` forwards its ports to `127.0.0.1` on the Mac. Swarm's routing mesh delivers traffic arriving there to tasks on any node. Other VMs forward no ports, so they do not clash. devstack does not check whether a published port is already taken on the Mac (for example by a devstack `postgres` on 5432); Lima skips such a forward.

### Errors
Every error exits 1 with a `devstack:` message, as the rest of devstack does. Errors from `limactl` or Docker inside a VM include the node name and the tool's last message.

## Access and permissions
Single local user. No sudo is needed: Lima's user-v2 network needs no privileged helper. Anyone who can run devstack can create, stop and delete the cluster.

## Business rules
- Defaults: 1 manager, 2 workers, 2 CPUs, 2GiB memory and 20GiB disk per VM, `--timeout` 10m.
- Limits: `--managers` 1, 3 or 5; `--workers` 0-5; `--cpus` >= 1; `--memory` >= 1GiB; `--disk` >= 10GiB. Memory and disk accept Lima-style sizes (`2GiB`, `512MiB`).
- One cluster per Mac. VM names are fixed: `devstack-swarm-manager-<n>` and `devstack-swarm-worker-<n>`, numbered from 1. Node hostnames match the VM names.
- Docker Engine version is pinned in devstack and the same on every node.
- The cluster's node counts are recorded when it is created, so `status` and `create` know which nodes should exist.

## Scope
- In scope: the five `swarm` commands above, the docker context, port forwarding from the first manager, README section, unit tests with a fake `limactl`, and VM integration tests behind the `swarm` build tag.
- Out of scope: deploying devstack catalog services to the Swarm; routing Swarm services through the devstack proxy; adding or removing nodes on an existing cluster (scale); resizing VMs; more than one cluster; Linux hosts; socket_vmnet or other Lima networks; locking against two `create` runs at once; checking host-port clashes.
- Must stay unchanged: every existing devstack command and its output; `go test -tags integration` must not boot VMs; the shared proxy; the user's current docker context (except when delete removes the context in use).
