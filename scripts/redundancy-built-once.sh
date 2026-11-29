#!/usr/bin/env bash
# Check between two scenarios on the same deployment: the next one
# builds nothing. Each scenario builds with "up --build", so that it also
# runs on its own. When the image of the first one stays, a build of the
# same commit must take every step from the cache. Without this check a
# file that a scenario writes into the build context would make the next
# scenario compile the Go code again, and only take longer.
set -e
cd "$(dirname "$0")/.."

out="$(docker compose --progress plain build 2>&1)"
step="$(grep -E '^#[0-9]+ \[[^]]* build [0-9]+/[0-9]+\] RUN .* go build ' <<<"$out" | head -n 1 | cut -d ' ' -f 1 || true)"
if [ -z "$step" ]; then
  echo "the build printed no step of go build"
  echo "$out"
  exit 1
fi
if ! grep -qx "$step CACHED" <<<"$out"; then
  echo "go build ran again on the same commit:"
  echo "$out"
  exit 1
fi
echo "go build came from the cache ($step)"
