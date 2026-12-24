OAPI_CODEGEN := github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
SQLC         := github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0

.PHONY: generate check-generated test build docker dev

generate: ## Regenerate code from the API spec and the SQL files
	go run $(OAPI_CODEGEN) -config api/oapi-codegen.yaml api/openapi.yaml
	go run $(SQLC) generate

check-generated: generate ## Fail if generated code was not up to date
	git diff --exit-code -- internal/api internal/store/db

test:
	go vet ./...
	go test ./...

build:
	CGO_ENABLED=0 go build -trimpath -o bin/beekeeper ./cmd/beekeeper

docker:
	docker build -t beekeeper .

dev: ## Run the server with a local login provider
	docker compose -f dev/compose.yaml up -d
	BEEKEEPER_PUBLIC_URL=http://localhost:8080 \
	BEEKEEPER_LISTEN=127.0.0.1:8080 \
	BEEKEEPER_OIDC_ISSUER=http://localhost:8090 \
	BEEKEEPER_OIDC_CLIENT_ID=beekeeper \
	BEEKEEPER_OIDC_CLIENT_SECRET=beekeeper-dev-secret \
	BEEKEEPER_SUPER_ADMINS=dev-admin \
	go run ./cmd/beekeeper
