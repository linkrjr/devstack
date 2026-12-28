# devstack command shortcuts and help

Type: FEATURE
Tech stack: Go (standard library, existing hand-rolled command dispatcher, no new dependencies), go test; CI runs gofmt, go vet and unit tests

## Problem
Typing full devstack command names is slow for commands run many times a day (`status`, `logs`, `up`, `down`). The help screen today is a single comma-separated list of command names. It doesn't say what any command does, which flags it takes or which ones need Docker, so users have to open the README.

## User stories
- As a devstack user, I can type a short alias such as `devstack s` or `devstack u postgres` so that everyday commands are faster to run.
- As a devstack user, I can run `devstack -h` to see every command, its shortcut, its usage and what it does, without opening the README.
- As a devstack user, I can run `devstack <command> -h` to see help for just that command, even when Docker is not running.

## Acceptance criteria
- AC1: Each shortcut runs the same command as its full name: `s` = status, `ls` = list, `l` = logs, `c` = config, `d` = down, `u` = up, `e` = env, `ol` = ollama, `pr` = project, `sw` = swarm.
- AC2: A shortcut passes every following argument and flag through unchanged. For example, `devstack u --timeout 5m postgres redis` behaves exactly like `devstack up --timeout 5m postgres redis`, and `devstack ol pull llama3` like `devstack ollama pull llama3`.
- AC3: A shortcut gives the same output and exit code as its full name for the same arguments, including errors.
- AC4: `devstack ls` and `devstack sw ...` run without a Docker daemon, as `list` and `swarm` do. Every other shortcut fails with the same Docker error as its full name when Docker is unavailable.
- AC5: `devstack`, `devstack help`, `devstack -h` and `devstack --help` print the help screen to stdout and exit 0.
- AC6: The help screen has one entry per command, in a fixed order. Each entry shows the shortcut and full name (e.g. `u, up`), a usage line with flags and arguments, and a 1–2 sentence explanation.
- AC7: The help screen lists the subcommands of `ollama` (`ls`, `pull <model>...`), `config` (`create [--force]`), `project` (`compose`) and `swarm` (`create`, `start`, `stop`, `status`, `delete`), each with a short explanation.
- AC8: The help screen says that `list` and `swarm` don't need Docker, and that every other command acts on the current folder's stack.
- AC9: `devstack <command> -h` and `devstack <command> --help`, with either the full name or the shortcut, print only that command's help section to stdout and exit 0.
- AC10: `devstack <command> -h` doesn't check for Docker, so it succeeds with Docker stopped.
- AC11: Per-command help applies only when `-h`/`--help` is the first argument after the command. `devstack swarm create -h` and `devstack up postgres -h` behave as they do today.
- AC12: An unknown command (e.g. `devstack x`) still prints `devstack: unknown command "x"`, then the help screen on stderr, and exits 1.
- AC13: Usage and error messages printed by commands keep the full command name (e.g. `usage: devstack down [--volumes]`), even when the user typed a shortcut.
- AC14: Every command, flag and subcommand that works today still works unchanged under its full name.
- AC15: The README Commands table shows each command's shortcut next to its full name.
- AC16: The devstack Claude skill (SKILL.md) mentions that the shortcuts exist and lists each shortcut with its command.

## Detailed behaviour
**Shortcuts.** The ten shortcuts are exact aliases of their commands, and only as the first argument. `ls` as a top-level command means `list`. `devstack ollama ls` still means "list Ollama models", because subcommand names don't change.

**Help screen** (`devstack`, `devstack help`, `-h`, `--help`):
- A header: `Usage: devstack <command> [args]`, plus a line saying commands act on the current folder's stack unless noted.
- One section per command, in this order: up, down, status, logs, env, list, config, ollama, project, swarm. Each section has a heading line with the shortcut, name and usage (e.g. `u, up [--timeout 120s] [service...]`), then an indented 1–2 sentence explanation along these lines:
  - **up:** Starts the named services, or the ones in devstack.yaml, or the ones picked in an interactive checklist. Waits until they are healthy and prints connection details.
  - **down:** Stops and removes the project's containers. Data is kept unless `--volumes` is given.
  - **status:** Shows each of the project's services with its state and connection details.
  - **logs:** Follows the logs of the named services, or of all the project's services, until Ctrl-C.
  - **env:** Prints `KEY=VALUE` lines for the project's running services, ready for a `.env` file.
  - **list:** Shows the service catalog: names, default versions, host ports and proxy hostnames. Doesn't need Docker.
  - **config:** `create [--force]` writes `devstack.yaml` from the project's running containers.
  - **ollama:** `ls` lists the project's Ollama models; `pull <model>...` downloads models.
  - **project:** `compose` prints a Compose file for an app container that joins the stack's network.
  - **swarm:** Runs a local Docker Swarm in Lima VMs, from any folder. Subcommands: create, start, stop, status, delete. Doesn't need Docker.
- A footer pointing to `devstack <command> -h` for one command's help.

**Per-command help** (`devstack <command|shortcut> -h|--help`) prints the same section the help screen shows for that command, and nothing else. It skips the Docker check and exits 0.

**Errors.** An unknown command prints the same message as today, then the help screen on stderr, and exits 1. A command run through a shortcut gives exactly the same errors as its full name.

There are no loading or empty states. All new output is static text, and the commands themselves don't change.

## Access and permissions
Anyone who can run the devstack binary. No permission differences.

## Business rules
- The shortcuts are fixed, not configurable: s, ls, l, c, d, u, e, ol, pr, sw.
- `-h` and `--help` are recognised at the top level, or as the first argument after a command.
- Help text goes to stdout, except when it is shown because of an unknown command; then it goes to stderr.

## Scope
- In scope: the ten top-level shortcuts; the richer help screen; `devstack <command> -h|--help`; updates to the README Commands table and the devstack SKILL.md.
- Out of scope: shortcuts for subcommands (e.g. `sw st`); `devstack help <command>`; help for deeper subcommands (`swarm create -h`); shell completion; moving to a CLI framework.
- Must stay unchanged: every full command name, flag, subcommand, output and exit code; which commands skip the Docker check; the `devstack:` error prefix and exit status 1 on errors; full command names in usage and error messages.
