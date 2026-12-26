# The Linux in which the tests and the measurements run on a developer's computer (README.md, Development). It holds only what the scripts and the tests need: the checkout is mounted read-only at /source, and everything that is installed or built stands in the volume /workspace, so a changed file needs no new image. scripts/container.mjs builds and runs it.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979

RUN apt-get update \
  && apt-get install --yes --no-install-recommends ca-certificates curl git jq libatomic1 python3 rsync strace \
  && rm -rf /var/lib/apt/lists/*

# CI: a tool that is missing fails the tests. HOME and TTSC_CACHE_DIR: the caches of npm, Go, golangci-lint and ttsc stay in the volume, npm ci does not delete them, and scripts/container-entrypoint.sh finds the locks of ttsc, also of a command that starts it directly.
ENV CI=true \
  HOME=/workspace/.cache/home \
  TTSC_CACHE_DIR=/workspace/.cache/ttsc

WORKDIR /workspace
ENTRYPOINT ["/source/scripts/container-entrypoint.sh"]
