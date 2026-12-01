.PHONY: help
help: ## Help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'


.PHONY: mod
mod: ## Download GO dependencies.
	go mod tidy && go mod vendor

# Builds

.PHONY: build-go
build-go: mod ## Build the Go package
	CGO_ENABLED=0 go build ./...

# Tools

.PHONY: format
format: ## Format the code
	go run mvdan.cc/gofumpt@v0.9.1 -w .
	go run github.com/daixiang0/gci@v0.13.7 write --skip-generated --skip-vendor .

.PHONY: linter-go
linter-go: mod ## Run golangci-lint
	docker compose up --force-recreate --exit-code-from linter-go linter-go

# Tests

.PHONY: unit-tests
unit-tests: mod ## Run unit tests
	go test ./...	\
		-shuffle=on 			\
		-covermode=atomic 		\
		-count=1				\
        -failfast 				\
      	-coverprofile=coverage.out && \
    go run github.com/boumenot/gocover-cobertura@v1.5.0 < coverage.out > coverage.xml
