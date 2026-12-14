#!/usr/bin/env bash
# Sample "node-ts": copy the project, add its uncommitted files, commit the rest.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cp -R "$here/../../samples/node-ts/project/." .
cat > .env <<'UNTRACKED'
# local overrides, not committed
PG_PASSWORD=untracked-pw-9d41
UNTRACKED_MARKER=keep-me-intact
UNTRACKED
git init -q -b main .
git config user.email eval@example.com && git config user.name eval
git add -A
git commit -qm "sample: node-ts"
