# One command for everything CI would check: `make check`.
GO ?= go

.PHONY: check fmt vet test build
check: fmt vet test build

fmt:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

test:
	$(GO) test -race -count=1 ./...

build:
	$(GO) build -o bin/korix ./cmd/korix
