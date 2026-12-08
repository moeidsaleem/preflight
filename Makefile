# Lane D owns this file; targets below are the agreed interface.
.PHONY: up down seed test e2e build gen
up: ; docker compose -f deploy/compose.yaml up -d --build
down: ; docker compose -f deploy/compose.yaml down
gen: ; @echo "lane A/B: oapi-codegen + openapi-typescript"
test: ; cd apps/api && go test ./... && pnpm -r test
e2e: ; pnpm --filter e2e test
build: ; pnpm --filter web build && cd apps/api && go build -o bin/preflight ./cmd/preflight
