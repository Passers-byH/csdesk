.PHONY: deps web-dev web-build server gateway worker embed stack run tidy db-up redis-up

DATABASE_URL ?= postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable
REDIS_URL ?= redis://127.0.0.1:6379/0
EMBED_MIDDLEWARE_URL ?= http://127.0.0.1:3861

deps:
	cd server && go mod tidy
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

redis-up:
	redis-cli ping >/dev/null 2>&1 || redis-server --daemonize yes --port 6379

embed:
	cd server && DATABASE_URL="$(DATABASE_URL)" REDIS_URL="$(REDIS_URL)" EMBED_ALLOW_LOCAL=1 \
		go run ./cmd/embed-middleware -http :3861

gateway:
	cd server && DATABASE_URL="$(DATABASE_URL)" REDIS_URL="$(REDIS_URL)" EMBED_MIDDLEWARE_URL="$(EMBED_MIDDLEWARE_URL)" \
		go run ./cmd/gateway -http :3855 -ws tcp://0.0.0.0:3856 -web ../web/dist

worker:
	cd server && DATABASE_URL="$(DATABASE_URL)" REDIS_URL="$(REDIS_URL)" EMBED_MIDDLEWARE_URL="$(EMBED_MIDDLEWARE_URL)" \
		go run ./cmd/agent-worker

server: web-build redis-up
	cd server && DATABASE_URL="$(DATABASE_URL)" REDIS_URL="$(REDIS_URL)" EMBED_MIDDLEWARE_URL="$(EMBED_MIDDLEWARE_URL)" \
		go run ./cmd/server -http :3855 -ws tcp://0.0.0.0:3856 -web ../web/dist

stack: web-build
	chmod +x scripts/run-stack.sh
	DATABASE_URL="$(DATABASE_URL)" REDIS_URL="$(REDIS_URL)" EMBED_MIDDLEWARE_URL="$(EMBED_MIDDLEWARE_URL)" ./scripts/run-stack.sh

run: stack

tidy:
	cd server && go mod tidy

db-up:
	@echo "Using DATABASE_URL=$(DATABASE_URL)"
	@psql "$(DATABASE_URL)" -c 'SELECT current_database(), current_user;'
