.PHONY: build install test lint lint-fix clean run release snapshot homebrew-formula

BINARY_NAME := lazymake
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GOFLAGS = -v -race
LDFLAGS = -ldflags "-X github.com/rshelekhov/lazymake/version.Version=$(VERSION)"
BUILD_DIR ?= ./bin

build: ## Build the application
	go build $(LDFLAGS) -o lazymake ./cmd/lazymake

install: ## Install to GOPATH/bin (requires GOPATH/bin in PATH)
	go install $(LDFLAGS) ./cmd/lazymake

install-system: ## Install to /usr/local/bin (requires sudo)
	go build $(LDFLAGS) -o lazymake ./cmd/lazymake
	sudo mv lazymake /usr/local/bin/

run: ## Run the application without installing
	go run cmd/lazymake/main.go

test: ## Run all tests
	go test ./...

lint: ## Run golangci-lint
	golangci-lint run

lint-fix: ## Run golangci-lint and auto-fix issues
	golangci-lint run --fix

clean: ## Clean build artifacts
	rm -f lazymake

snapshot: ## Test release build locally (doesn't publish)
	goreleaser release --snapshot --clean
	$(MAKE) homebrew-formula

homebrew-formula: ## Render the tap formula from the archives in dist/
	erb -T - packaging/lazymake.rb.erb > dist/lazymake.rb
	ruby -c dist/lazymake.rb

release: ## Show release instructions
	@echo "See RELEASE.md for the release checklist. Pushing a version tag publishes the release."
