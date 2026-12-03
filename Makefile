.PHONY: deps web-dev web-build server run tidy db-up

DATABASE_URL ?= postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable

deps:
	cd server && go mod tidy
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

server:
	cd server && DATABASE_URL="$(DATABASE_URL)" go run ./cmd/server -http :3855 -ws tcp://0.0.0.0:3856 -web ../web/dist

run: web-build
	cd server && DATABASE_URL="$(DATABASE_URL)" go run ./cmd/server -http :3855 -ws tcp://0.0.0.0:3856 -web ../web/dist

tidy:
	cd server && go mod tidy

db-up:
	@echo "Using DATABASE_URL=$(DATABASE_URL)"
	@psql "$(DATABASE_URL)" -c 'SELECT current_database(), current_user;'
