.PHONY: build integration check fmt fmt-check vet lint test web clean

# `go build` alone also works, but embeds whatever web/dist contains.
build: web
	go build -trimpath -o bin/pandarun ./cmd/pandarun

# The Go steps embed web/dist, so they start after the frontend build. They are
# independent of each other, so `make -j check` runs them in parallel.
check: fmt-check web
	$(MAKE) vet lint test

fmt:
	gofmt -w cmd internal web/*.go

fmt-check:
	@out=$$(gofmt -l cmd internal web/*.go) || exit 1; \
	if [ -n "$$out" ]; then echo "Run 'make fmt' to format:"; echo "$$out"; exit 1; fi

vet:
	go vet -tags integration ./...

lint:
	golangci-lint run --build-tags integration

test:
	go test -race ./...

# Needs a working isolate installation; see docs/installation.md.
integration:
	go test -race -count=1 -tags integration ./internal/sandbox ./internal/api

web: web/node_modules/.package-lock.json
	npm --prefix web run typecheck
	npm --prefix web test
	npm --prefix web run build

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	npm --prefix web ci
	@touch $@

clean:
	rm -rf bin
	find web/dist -mindepth 1 ! -name .gitkeep -delete
