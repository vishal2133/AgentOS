#!/usr/bin/env bash
# Run from the repository root after the stack smoke test.
set -euo pipefail
out=tmp/release-${GITHUB_SHA:-local}
if [ -e "$out" ]; then
  echo "Use a clean output directory for the release." >&2
  exit 1
fi
mkdir -p "$out/infra/docker"
cp compose.stack.yaml compose.stack.lab.yaml stack.ps1 DEPLOYMENT.md "$out/"
cp infra/docker/init.sql "$out/infra/docker/"
docker image save agentos-api:local agentos-worker:local agentos-web:local postgres:18-alpine | gzip -1 > "$out/images.tar.gz"
cd "$out"
sha256sum images.tar.gz compose.stack.yaml compose.stack.lab.yaml stack.ps1 DEPLOYMENT.md infra/docker/init.sql > SHA256SUMS
sha256sum -c SHA256SUMS
