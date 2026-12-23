#!/bin/sh
# Makes a checkout ready for work on Linux: Node.js into .tools/node, the npm packages, the z3 platform packages and golangci-lint. What is in place already is kept, so it can run again at any time.
set -eu
cd "$(dirname "$0")/.."

# The digests are published in https://nodejs.org/dist/v26.15.1/SHASUMS256.txt.
node_version=26.15.1
system="$(uname -s)-$(uname -m)"
case "$system" in
  Linux-x86_64)
    platform=linux-x64
    digest=1866b4e5a0116e006cdffd40c32980429760613406df18fa5e8900efd0a662cd
    ;;
  Linux-aarch64)
    platform=linux-arm64
    digest=445cbe20f8dd106dabd470c81bcb0f7758684dac81dc2b68dffcb8af6de927b5
    ;;
  *)
    echo "setup: Node.js is pinned only for Linux on x64 and arm64 (got $system). On another system run: npm run container" >&2
    exit 1
    ;;
esac

if [ "$(.tools/node/bin/node --version 2>/dev/null)" != "v$node_version" ]; then
  temporary=$(mktemp -d "${TMPDIR:-/tmp}/easter-proven-ts-XXXXXX")
  trap 'rm -rf "$temporary"' EXIT
  trap 'exit 1' HUP INT TERM
  archive="$temporary/node.tar.gz"
  curl --fail --silent --show-error --location --proto '=https' --output "$archive" \
    "https://nodejs.org/dist/v$node_version/node-v$node_version-$platform.tar.gz"
  echo "$digest  $archive" | sha256sum --check --quiet
  # The directory gets its final name only when it is complete.
  rm -rf .tools/node .tools/node.partial
  mkdir -p .tools/node.partial
  tar --extract --gzip --file "$archive" --directory .tools/node.partial --strip-components=1
  mv .tools/node.partial .tools/node
fi
PATH="$PWD/.tools/node/bin:$PATH"
export PATH

# npm ci deletes node_modules, and this stamp with it: a run that stops halfway installs again.
stamp=node_modules/.setup.sha256
if ! sha256sum --check --status "$stamp" 2>/dev/null; then
  npm ci --no-audit --no-fund
  sha256sum package.json package-lock.json packages/*/package.json >"$stamp"
fi
npm run --silent solvers:build
npm run --silent golangci-lint:install
echo "setup: ready. Node.js $node_version stands in .tools/node/bin; put it on PATH."
