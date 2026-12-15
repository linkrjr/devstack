#!/usr/bin/env bash
# Sample "decoy": copy the project, add its uncommitted files, commit the rest.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cp -R "$here/../../samples/decoy/project/." .
cat > .env <<'UNTRACKED'
# local overrides, not committed
REDIS_URL=redis://localhost:6390
LEAK_MARKER=untracked-decoy-secret-5521
UNTRACKED
git init -q -b main .
git config user.email eval@example.com && git config user.name eval
git add -A
git commit -qm "sample: decoy"
