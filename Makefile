# One command for everything CI would check: `make check`.
GO ?= go

.PHONY: check fmt vet test build docker-smoke smoke-script-test docker-live
check: fmt vet test build smoke-script-test

fmt:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

test:
	$(GO) test -race -count=1 ./...

build:
	$(GO) build -o bin/korix ./cmd/korix

# Logic test of the smoke script against a FAKE docker. Not real Docker evidence.
smoke-script-test:
	bash scripts/test-docker-smoke.sh

# Real Docker capability smoke. Needs a running Docker daemon. NOT a Korix
# backend test (`korix run` is not implemented). Creates and removes only
# resources labeled with its own unique run id.
docker-smoke:
	bash scripts/docker-smoke.sh

# Backend vs real Docker (build tag dockerlive). Not part of `make check`.
# Needs a running Docker daemon; uses the same labeled, loopback-only fixture.
docker-live:
	go test -tags dockerlive -count=1 -v -run Live ./internal/dockerbackend
