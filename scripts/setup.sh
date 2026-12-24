#!/bin/sh
# Makes a checkout ready for work on Linux: Node.js, the npm packages, the z3 platform packages and golangci-lint. What is in place already is kept, so it can run again at any time.
set -eu
cd "$(dirname "$0")/.."

# Prints a constant of scripts/settings.mjs, where the settings of the scripts stand. Node.js, which could import it, is what this script installs.
setting() {
  value=$(sed -n "s/^const $1 = \"\(.*\)\";\$/\1/p" scripts/settings.mjs)
  if [ -z "$value" ]; then
    echo "setup: scripts/settings.mjs has no line that sets $1" >&2
    exit 1
  fi
  echo "$value"
}

project=$(setting PROJECT_NAME)
releases=$(setting NODE_RELEASES_ADDRESS)
node_version=$(setting NODE_VERSION)
node_directory=$(setting NODE_DIRECTORY)
system="$(uname -s)-$(uname -m)"
case "$system" in
  Linux-x86_64)
    platform=linux-x64
    digest=$(setting NODE_LINUX_X64_SHA256)
    ;;
  Linux-aarch64)
    platform=linux-arm64
    digest=$(setting NODE_LINUX_ARM64_SHA256)
    ;;
  *)
    echo "setup: Node.js is pinned only for Linux on x64 and arm64 (got $system). On another system run: npm run container" >&2
    exit 1
    ;;
esac

if [ "$("$node_directory/bin/node" --version 2>/dev/null)" != "v$node_version" ]; then
  temporary=$(mktemp -d "${TMPDIR:-/tmp}/$project-XXXXXX")
  trap 'rm -rf "$temporary"' EXIT
  trap 'exit 1' HUP INT TERM
  archive="$temporary/node.tar.gz"
  curl --fail --silent --show-error --location --proto '=https' --output "$archive" \
    "$releases/v$node_version/node-v$node_version-$platform.tar.gz"
  echo "$digest  $archive" | sha256sum --check --quiet
  # The directory gets its final name only when it is complete.
  rm -rf "$node_directory" "$node_directory.partial"
  mkdir -p "$node_directory.partial"
  tar --extract --gzip --file "$archive" --directory "$node_directory.partial" --strip-components=1
  mv "$node_directory.partial" "$node_directory"
fi
PATH="$PWD/$node_directory/bin:$PATH"
export PATH

# npm ci deletes node_modules, and this stamp with it: a run that stops halfway installs again.
stamp=node_modules/.setup.sha256
if ! sha256sum --check --status "$stamp" 2>/dev/null; then
  npm ci --no-audit --no-fund
  sha256sum package.json package-lock.json packages/*/package.json >"$stamp"
fi
npm run --silent solvers:build
npm run --silent golangci-lint:install
echo "setup: ready. Node.js $node_version stands in $node_directory/bin; put it on PATH."
