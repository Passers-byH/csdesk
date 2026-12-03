.PHONY: deps web-dev web-build server run tidy

deps:
	cd server && go mod tidy
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

server:
	cd server && go run ./cmd/server -http :3855 -ws tcp://0.0.0.0:3856 -web ../web/dist -data ./data

run: web-build
	cd server && go run ./cmd/server -http :3855 -ws tcp://0.0.0.0:3856 -web ../web/dist -data ./data

tidy:
	cd server && go mod tidy
