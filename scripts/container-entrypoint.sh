#!/bin/sh
# Runs inside the container of the Dockerfile: copies the mounted checkout into the volume, prepares it there with scripts/setup.sh and runs the given command. The files Git ignores (installed packages, caches, build output) are neither copied nor deleted.
set -eu

rsync --archive --no-owner --no-group --delete --filter=':- .gitignore' --exclude=/.git /source/ /workspace/

# A run that was killed leaves the locks of Git in the volume, and every later run would stop at them. Only one container uses the volume, so no lock belongs to a running Git.
rm -f .git/*.lock

# The tests ask Git for the files of the repository, and the .git of a worktree points outside of what is mounted.
git init --quiet
git add --all

scripts/setup.sh
PATH="/workspace/.tools/node/bin:$PATH"
export PATH
exec "$@"
