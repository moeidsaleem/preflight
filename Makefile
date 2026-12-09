# Preflight: everything CI does also runs here (GitHub Actions billing may be off).
# `make help` lists targets. Local stack ports: app 8088, keycloak 8180, mailpit 8125, grafana 3010.
SHELL := /bin/bash
DEV   := docker compose -f deploy/compose.dev.yml
APP_PORT ?= 8088
BASE_URL ?= http://localhost:$(APP_PORT)
IMAGE ?= preflight-app
TAG   ?= dev
# Local toolchain may be an older 1.26.x with stdlib CVEs; scans use the latest patch release.
GOTC ?= go1.26.11
GOLANGCI ?= github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

.PHONY: docs help dev infra down logs reset seed realm dashboards gen test test-api test-web e2e e2e-mobile build image lint vet vuln sbom lighthouse handoff compose-check infra-check

infra-check: ## guards for the deploy hardening (caddy block, brute force, mailpit auth, SHA-only tags, frozen lockfiles)
	node --test scripts/infra-check.test.mjs

help: ## list targets
	@grep -E '^[a-z0-9-]+:.*##' $(MAKEFILE_LIST) | sed 's/:.*## /\t/' | column -t -s $$'\t'

dev: ## full local stack in containers (build app image, run everything), then print URLs
	$(DEV) --profile app up -d --build --wait
	@echo; echo "app      http://localhost:$(APP_PORT)"; echo "keycloak http://localhost:8180  (admin/admin; demo password: preflight)"; echo "mailpit  http://localhost:8125"; echo "grafana  http://localhost:3010"

infra: ## only postgres, nats, keycloak, mailpit, lgtm, grafana (run api and web natively)
	$(DEV) up -d --wait

down: ## stop the local stack (keeps data)
	$(DEV) --profile app down

logs: ## follow app logs
	$(DEV) --profile app logs -f --tail=100 app

reset: ## LOCAL ONLY: wipe local data volumes and rebuild (project preflight-dev; never touches Maximus)
	$(DEV) --profile app down -v
	$(MAKE) dev
	$(MAKE) seed

seed: ## load demo data into the local database (idempotent)
	cd apps/api && DATABASE_URL="postgres://preflight:preflight@localhost:5442/preflight?sslmode=disable" go run ./cmd/seed

realm: ## regenerate the Keycloak realm users from docs/demo-users.csv
	node scripts/gen-realm.mjs

dashboards: ## regenerate Grafana dashboards-as-code
	node scripts/gen-dashboards.mjs

gen: ## contract codegen (owned by core and web; no-op until they land it)
	@pnpm -r --if-present run gen

test: test-api test-web ## unit and integration tests (needs Docker for Postgres integration tests)

test-api:
	cd apps/api && go test ./... -count=1

test-web:
	pnpm -r --if-present run typecheck && pnpm -r --if-present run test

e2e: ## Playwright against BASE_URL (default: the local stack; start it with `make dev` and `make seed`)
	BASE_URL=$(BASE_URL) MAILPIT_URL=$${MAILPIT_URL:-http://localhost:8125} KEYCLOAK_URL=$${KEYCLOAK_URL:-http://localhost:8180} pnpm --filter @preflight/e2e test

e2e-mobile: ## Playwright, 390px project only
	BASE_URL=$(BASE_URL) pnpm --filter @preflight/e2e test --project=mobile

docs: ## build the docs site (Astro/Starlight) into apps/docs/dist (the image builds its own copy)
	cd apps/docs && pnpm install --frozen-lockfile --ignore-workspace && pnpm build

build: docs ## docs, web, the Go binary, then the container image
	pnpm -r --if-present run build
	cd apps/api && go build -o bin/preflight ./cmd/api
	$(MAKE) image

image: ## build the OCI image (docker; podman works with the same Dockerfile)
	docker build -f deploy/Dockerfile -t $(IMAGE):$(TAG) --build-arg VERSION=$(TAG) --build-arg COMMIT=$$(git rev-parse --short HEAD) --build-arg BUILT_AT=$$(date -u +%FT%TZ) .

lint: vet ## golangci-lint + eslint
	cd apps/api && (command -v golangci-lint >/dev/null && golangci-lint run ./... || GOTOOLCHAIN=$(GOTC) go run $(GOLANGCI) run ./...)
	pnpm -r --if-present run lint

vet:
	cd apps/api && go vet ./...

vuln: ## govulncheck
	cd apps/api && GOTOOLCHAIN=$(GOTC) go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...

sbom: ## SPDX SBOM of the image into dist/sbom/ (syft, via container)
	mkdir -p dist/sbom
	docker run --rm -v /var/run/docker.sock:/var/run/docker.sock anchore/syft:latest $(IMAGE):$(TAG) -o spdx-json > dist/sbom/preflight-app.spdx.json
	docker run --rm -v /var/run/docker.sock:/var/run/docker.sock anchore/syft:latest $(IMAGE):$(TAG) -o table > dist/sbom/preflight-app.txt
	@ls -la dist/sbom

lighthouse: ## mobile Lighthouse of the sign-in page and home, reports in docs/lighthouse/
	BASE_URL=$(BASE_URL) bash scripts/lighthouse.sh

handoff: ## build image + bundle for the server owner into dist/handoff/
	bash scripts/deploy.sh

compose-check: ## validate both compose files
	@printf 'POSTGRES_PASSWORD=x\nAPP_DB_PASSWORD=x\nKEYCLOAK_DB_PASSWORD=x\nAUDIT_HMAC_KEY=x\nKEYCLOAK_ADMIN_PASSWORD=x\nGRAFANA_ADMIN_PASSWORD=x\nSESSION_SECRET=x\nSCIM_TOKEN=x\nMAILPIT_BASIC_AUTH=a:b\nPREFLIGHT_TAG=x\n' > $${TMPDIR:-/tmp}/pf-check.env
	docker compose -f deploy/compose.yml --env-file $${TMPDIR:-/tmp}/pf-check.env config -q && echo "prod compose ok"
	$(DEV) --profile app config -q && echo "dev compose ok"
	@rm -f $${TMPDIR:-/tmp}/pf-check.env
