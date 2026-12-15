.DEFAULT_GOAL := help

GO ?= go

.PHONY: build vet test lint.defensive tidy format help

build: ## Build all packages
	$(GO) build ./...

vet: ## Run go vet
	$(GO) vet ./...

test: ## Run unit tests with race detector
	$(GO) test -race -short -count=1 ./pkg/...

lint.defensive: ## Run defensive golangci-lint gate
	golangci-lint run -c .golangci-defensive.yaml ./pkg/...

tidy: ## Run go mod tidy
	$(GO) mod tidy

format: ## Format Go files
	gofmt -s -w ./pkg

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n\nTargets:\n"} /^[a-zA-Z0-9._-]+:.*?##/ { printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
