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
docker run -d --name "$base-origin" -p 127.0.0.1::8081 \
  -v "$PWD/tests/failover_origin.py:/origin.py:ro" python:3.12-alpine python /origin.py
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
curl() { command curl -q --noproxy '*' --max-time 8 "$@"; }
post() {
  curl -sS -o /dev/null -w '%{http_code}' --data 'increment' "$url/$1"
}
check_count() {
  actual=$(docker exec "$base-origin" wget -T 2 -qO- http://127.0.0.1:3000/count)
  if [ "$actual" != "$1" ]; then
    echo "Expected $1 accepted POSTs, got $actual" >&2
    return 1
  fi
}
curl --retry 8 --retry-delay 1 --retry-all-errors --max-time 4 -fsS "$url/" | grep origin-ready
test "$(post write)" = 200
check_count 1
# Origin accepts the write but closes without sending a response.
test "$(post disconnect)" = 502
check_count 2
# Prove the primary is active before interrupting it.
test "$(curl -sS -o /dev/null -w '%{http_code}' -A ARTEX "$url/.env")" = 429
# Interrupt the primary after commit, before headers reach Nginx.
post hold > "$tmp/status" &
pending=$!
for i in 1 2 3 4 5; do
  if check_count 3 2>/dev/null; then break; fi
  sleep 1
done
check_count 3
docker kill "$base-shield"
wait "$pending"
test "$(cat "$tmp/status")" = 502
check_count 3
# A fresh POST can safely fail over when the primary is unavailable.
test "$(post write)" = 200
check_count 4
curl --max-time 4 -fsS "$url/" | grep origin-ready
