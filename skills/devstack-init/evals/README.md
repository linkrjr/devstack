# devstack-init evals

Seven sample projects, each with an answer key, and the eval cases that grade `/devstack-init` against them. The layout is the one `claude plugin eval` reads (`cases/<name>/{case.yaml,prompt.md,scaffold.sh,graders/*.md}`).

| Sample | Expected stack |
|---|---|
| `node-ts` | postgres (shop/shop_local_pw/shopdb on 15432), redis, floci AWS |
| `python` | postgres 15, rabbitmq, a compose clash warning |
| `go` | kafka, lgtm added to an existing devstack.yaml that keeps mongodb and mailpit |
| `spring` | mysql with database `orders`, keycloak, a Flyway migration step |
| `monorepo` | one root stack (postgres, redis, rabbitmq, mailpit), one env file per app |
| `decoy` | nothing proposed; weak findings listed; ClickHouse unsupported |
| `nothing` | nothing found, no files written |

Each `samples/<name>/answer.json` is the answer key. `generate.ts` turns it into `samples/<name>/ANSWER.md` and the cases:

- `approval-<sample>`: runs `/devstack-init` and grades the proposal at the approval step (services and nothing extra, evidence, versions, credentials and ports, weak and unsupported findings, categories, env file, manual steps, no secret values, no file written, no service started).
- `e2e-node-ts` and `e2e-decoy`: the same run with the user's approval given in advance, graded on the started stack, the env file and the saved `DEVSTACK.md`. They need Docker and start real containers.
- `*-baseline`: the same graders for Claude with only the existing devstack skill, prompted in plain words because `/devstack-init` is not available to it.

Every case's `scaffold.sh` copies the sample into a fresh folder, adds the uncommitted file the sample needs (a gitignored `.env`), and commits the rest.

## Commands

Check that the generated cases are current and each answer key matches its sample (no model, no Docker):

    bun skills/devstack-init/evals/generate.ts --check

Regenerate after editing an `answer.json`:

    bun skills/devstack-init/evals/generate.ts

Run the evals (they call a model; the e2e cases also need Docker and the `devstack` CLI):

    claude plugin eval skills/devstack-init --scaffold --trust-plugin --allow-tools Bash Write Edit --no-publish --ablation none --case 'approval-*'
    claude plugin eval skills/devstack-init --scaffold --trust-plugin --allow-tools Bash Write Edit --no-publish --ablation none --case 'e2e-*'

`claude plugin eval` refuses to grant Bash when `~/.ssh/config` has an `Include` with a wildcard directory (for example `Include ~/.lima/*/ssh.config`). Run it with a `HOME` that has no `.ssh` folder, and link what the run needs into it:

    mkdir -p /tmp/evalhome && ln -s ~/.local /tmp/evalhome/.local && ln -s ~/.docker /tmp/evalhome/.docker && ln -s ~/Library /tmp/evalhome/Library
    HOME=/tmp/evalhome claude plugin eval ...

An e2e case leaves its stack running: run `devstack down --volumes` in the case's folder (`--keep-temp` keeps it), or remove the containers by project label.
