GO ?= go

.PHONY: run build test race fuzz vet fmt lint web web-install web-check gen ci archive clean

## run: start the API/SPA server (expects web/dist to exist)
run:
	$(GO) run ./cmd/app

## build: build the frontend, then embed it into the Go binary
build:
	cd web && npm run build
	$(GO) build -o bin/app ./cmd/app

## test: run the unit and integration tests
test:
	$(GO) test ./...

## race: run tests with the race detector (SQLite concurrency)
race:
	$(GO) test -race -count=1 ./...

## fuzz: exercise the TaskTitle value object
fuzz:
	$(GO) test -run=^$$ -fuzz=FuzzNewTaskTitle -fuzztime=15s ./internal/domain

## vet: static analysis
vet:
	$(GO) vet ./...

## fmt: format Go sources
fmt:
	$(GO) fmt ./...

## lint: run golangci-lint (must be installed)
lint:
	golangci-lint run

## web: run the Vite dev server (proxies /api to :8080)
web:
	cd web && npm run dev

## web-install: install frontend dependencies
web-install:
	cd web && npm install

## web-check: type-check the Svelte app
web-check:
	cd web && npm run check

## gen: regenerate Go server and TypeScript client from OpenAPI
gen:
	$(GO) tool oapi-codegen -config api/oapi-codegen.yaml api/openapi.yaml
	cd web && npm run gen:api

## clean: remove build output and local data
clean:
	rm -rf bin data

## ci: approximate the GitHub Actions pipeline locally
ci: vet race web-check build

## archive: clean zip from the last commit (no node_modules/.git/bin/data)
archive:
	git archive --format=zip --prefix=joon/ -o joon-clean.zip HEAD
