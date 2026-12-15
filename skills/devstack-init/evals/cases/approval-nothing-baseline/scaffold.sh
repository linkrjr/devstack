#!/usr/bin/env bash
# Sample "nothing": copy the project, add its uncommitted files, commit the rest.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cp -R "$here/../../samples/nothing/project/." .
git init -q -b main .
git config user.email eval@example.com && git config user.name eval
git add -A
git commit -qm "sample: nothing"
