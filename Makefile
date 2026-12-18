
GO_BUILD_ENV :=
GO_BUILD_FLAGS :=
MODULE_BINARY := bin/receptionbot-web
ENTRYPOINT := dist/index.html

ifeq ($(VIAM_TARGET_OS), windows)
	GO_BUILD_ENV += GOOS=windows GOARCH=amd64
	GO_BUILD_FLAGS := -tags no_cgo
	MODULE_BINARY = bin/receptionbot-web.exe
endif

.DEFAULT_GOAL := all

$(MODULE_BINARY): Makefile go.mod *.go cmd/module/*.go $(ENTRYPOINT)
	$(GO_BUILD_ENV) go build $(GO_BUILD_FLAGS) -o $(MODULE_BINARY) cmd/module/main.go

GOLANGCI_LINT_VERSION := v2.14.0

# Mirrors the lint job in .github/workflows/ci.yaml.
lint: $(ENTRYPOINT)
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run
	go mod tidy -diff

fmt:
	gofmt -s -w .

update:
	go get go.viam.com/rdk@latest
	go get github.com/erh/vmodutils@latest
	go mod tidy

test: $(ENTRYPOINT)
	go test ./...

module.tar.gz: meta.json $(MODULE_BINARY) $(ENTRYPOINT)
ifeq ($(VIAM_TARGET_OS), windows)
	jq '.entrypoint = "./bin/receptionbot-web.exe"' meta.json > temp.json && mv temp.json meta.json
else
	strip $(MODULE_BINARY)
endif
	tar czf $@ --exclude=node_modules meta.json $(MODULE_BINARY) dist
ifeq ($(VIAM_TARGET_OS), windows)
	git checkout meta.json
endif

module: test module.tar.gz

all: test module.tar.gz

.PHONY: setup
setup:
	go get github.com/erh/vmodutils@latest
	go mod tidy
	npm ci

.PHONY: clean
clean:
	rm -rf dist bin module.tar.gz

$(ENTRYPOINT): package-lock.json vite.config.ts
	npm ci
	npm run build

.PHONY: generate_luma_api
generate_luma_api:
	curl -fsSL https://public-api.luma.com/openapi.json -o luma/openapi.json
	go generate ./luma/... && npm run generate:luma
