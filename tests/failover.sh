#!/bin/sh
# Linux Docker integration test. Three containers share one private loopback.
set -eu
base="af-fallback-$$"
tmp=$(mktemp -d)
cleanup() {
  docker rm -f "$base-edge" "$base-shield" "$base-origin" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
printf 'server { listen 127.0.0.1:3000; location / { return 200 "origin-ready"; } }\n' > "$tmp/origin.conf"
docker run -d --name "$base-origin" -p 127.0.0.1::8081 \
  -v "$tmp/origin.conf:/etc/nginx/conf.d/default.conf:ro" nginx:alpine
docker run -d --name "$base-shield" --network "container:$base-origin" \
  -e AF_MODE=decoy -e UPSTREAM=http://127.0.0.1:3000 artexfight:test
docker exec "$base-origin" sh -ec '
  for i in 1 2 3 4 5; do
    if wget -qO- http://127.0.0.1:8080/ | grep -q origin-ready; then exit 0; fi
    sleep 1
  done
  exit 1'
docker run -d --name "$base-edge" --network "container:$base-origin" \
  -v "$PWD/examples/nginx.conf:/etc/nginx/conf.d/default.conf:ro" nginx:alpine
url="http://$(docker port "$base-origin" 8081/tcp)"
curl --retry 8 --retry-delay 1 --retry-all-errors --max-time 4 -fsS "$url/" | grep origin-ready
# Prove the primary is active before interrupting it.
test "$(curl -sS -o /dev/null -w '%{http_code}' -A ARTEX "$url/.env")" = 429
docker kill "$base-shield"
curl --max-time 4 -fsS "$url/" | grep origin-ready
