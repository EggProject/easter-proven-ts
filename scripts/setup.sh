#!/bin/sh
# Makes a checkout ready for work on Linux: Node.js and golangci-lint, which mise installs by mise.toml and mise.lock, the npm packages, and the z3 package of this platform. What is in place already is kept, so it can run again at any time.
set -eu
cd "$(dirname "$0")/.."

# Prints a constant of scripts/settings.mjs, where the settings of the scripts stand. Node.js, which could import it, is what this script installs.
setting() {
  value=$(sed -n -e "s/^const $1 = \"\([^\"]*\)\";\$/\1/p" -e "s/^const $1 = \([0-9][0-9]*\);\$/\1/p" scripts/settings.mjs)
  if [ -z "$value" ]; then
    echo "setup: scripts/settings.mjs has no line that sets $1" >&2
    exit 1
  fi
  echo "$value"
}

project=$(setting PROJECT_NAME)
tools="$PWD/$(setting TOOLS_DIRECTORY)"
version=$(setting MISE_VERSION)
system="$(uname -s)-$(uname -m)"
case "$system" in
  Linux-x86_64)
    platform=linux-x64
    digest=$(setting MISE_LINUX_X64_SHA256)
    ;;
  Linux-aarch64)
    platform=linux-arm64
    digest=$(setting MISE_LINUX_ARM64_SHA256)
    ;;
  *)
    echo "setup: mise is pinned only for Linux on x64 and arm64 (got $system). On another system run: npm run container" >&2
    exit 1
    ;;
esac

# The program has to have this name: mise takes another one for that of a tool.
mise="$tools/bin/mise"
if ! echo "$digest  $mise" | sha256sum --check --status 2>/dev/null; then
  temporary=$(mktemp -d "${TMPDIR:-/tmp}/$project-XXXXXX")
  trap 'rm -rf "$temporary"' EXIT
  trap 'exit 1' HUP INT TERM
  curl --fail --silent --show-error --location --proto '=https' \
    --retry "$(setting DOWNLOAD_RETRIES)" --retry-all-errors --output "$temporary/mise" \
    "$(setting MISE_RELEASES_ADDRESS)/v$version/mise-v$version-$platform"
  echo "$digest  $temporary/mise" | sha256sum --check --quiet
  chmod +x "$temporary/mise"
  mkdir -p "$tools/bin"
  mv "$temporary/mise" "$mise"
fi

# Everything stays in the checkout, and only its own configuration counts: a user of this computer or a folder above can have another one.
export MISE_DATA_DIR="$tools/mise" MISE_CACHE_DIR="$tools/mise/cache" MISE_STATE_DIR="$tools/mise/state"
export MISE_CONFIG_DIR="$tools/mise/config" MISE_SYSTEM_CONFIG_DIR="$tools/mise/config"
export MISE_TRUSTED_CONFIG_PATHS="$PWD" MISE_CEILING_PATHS="${PWD%/*}"
"$mise" install --locked
# The place of the installed programs has their versions in it, these links have not. A failure inside the arguments of ln would not stop the script, so the places are read first.
node=$("$mise" where node)
linter=$("$mise" which golangci-lint)
ln -sfn "$node/bin/node" "$tools/bin/node"
ln -sfn "$node/bin/npm" "$tools/bin/npm"
ln -sfn "$node/bin/npx" "$tools/bin/npx"
ln -sfn "$linter" "$tools/bin/golangci-lint"
PATH="$tools/bin:$PATH"
export PATH

# npm ci deletes node_modules, and this stamp with it: a run that stops halfway installs again.
stamp=node_modules/.setup.sha256
if ! sha256sum --check --status "$stamp" 2>/dev/null; then
  npm ci --no-audit --no-fund
  sha256sum package.json package-lock.json packages/*/package.json >"$stamp"
fi
# In the CI Turborepo builds it, and only where a task needs it.
if [ "${GITHUB_ACTIONS:-}" = "" ]; then
  npm run --silent solvers:build -- current
fi
echo "setup: ready. Node.js and golangci-lint stand in $tools/bin; put it on PATH."
