#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export DATABASE_URL="${DATABASE_URL:-postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable}"
export REDIS_URL="${REDIS_URL:-redis://127.0.0.1:6379/0}"
export EMBED_MIDDLEWARE_URL="${EMBED_MIDDLEWARE_URL:-http://127.0.0.1:3861}"
export EMBED_UPSTREAM_BASE="${EMBED_UPSTREAM_BASE:-https://dashscope.aliyuncs.com/compatible-mode/v1}"
export EMBED_UPSTREAM_MODEL="${EMBED_UPSTREAM_MODEL:-text-embedding-v2}"
# Production: leave EMBED_ALLOW_LOCAL unset/0 and configure vector upstream (admin or EMBED_UPSTREAM_KEY).
# Offline demo without keys: EMBED_ALLOW_LOCAL=1
export EMBED_ALLOW_LOCAL="${EMBED_ALLOW_LOCAL:-0}"
# Prefer admin「向量上游」or:
# EMBED_UPSTREAM_KEY=sk-...

mkdir -p /tmp/csdesk-logs

if ! redis-cli ping >/dev/null 2>&1; then
  echo "starting redis..."
  redis-server --daemonize yes --port 6379
fi

echo "building go services..."
(
  cd "$ROOT/server"
  go build -o /tmp/csdesk-gateway ./cmd/gateway
  go build -o /tmp/csdesk-agent-worker ./cmd/agent-worker
  go build -o /tmp/csdesk-embed-middleware ./cmd/embed-middleware
  go build -o /tmp/csdesk-im ./cmd/server
)

echo "starting embed-middleware (go) :3861"
pkill -f 'uvicorn app:app' 2>/dev/null || true
pkill -f '/tmp/csdesk-embed-middleware' 2>/dev/null || true
nohup /tmp/csdesk-embed-middleware -http :3861 -db "$DATABASE_URL" > /tmp/csdesk-logs/embed.log 2>&1 &
echo $! > /tmp/csdesk-logs/embed.pid
sleep 1

echo "starting agent-worker"
pkill -f '/tmp/csdesk-agent-worker' 2>/dev/null || true
nohup /tmp/csdesk-agent-worker -db "$DATABASE_URL" > /tmp/csdesk-logs/worker.log 2>&1 &
echo $! > /tmp/csdesk-logs/worker.pid

echo "starting gateway :3855 / :3856"
pkill -f '/tmp/csdesk-gateway' 2>/dev/null || true
pkill -f '/tmp/csdesk-im' 2>/dev/null || true
WEB_DIST="$ROOT/web/dist"
nohup /tmp/csdesk-gateway -http :3855 -ws tcp://0.0.0.0:3856 -web "$WEB_DIST" -db "$DATABASE_URL" > /tmp/csdesk-logs/gateway.log 2>&1 &
echo $! > /tmp/csdesk-logs/gateway.pid

sleep 2
echo "health:"
curl -s http://127.0.0.1:3855/api/health || true
echo
curl -s http://127.0.0.1:3861/health || true
echo
echo "logs in /tmp/csdesk-logs"
