.PHONY: build check fmt fmt-check vet lint test web clean

build:
	go build -trimpath -o bin/pandarun ./cmd/pandarun

# Prerequisites are independent, so `make -j check` runs them in parallel.
check: fmt-check vet lint test web

fmt:
	gofmt -w cmd internal

fmt-check:
	@out=$$(gofmt -l cmd internal) || exit 1; \
	if [ -n "$$out" ]; then echo "Run 'make fmt' to format:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

lint:
	golangci-lint run

test:
	go test -race ./...

web: web/node_modules/.package-lock.json
	npm --prefix web run typecheck
	npm --prefix web run build

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	npm --prefix web ci
	@touch $@

clean:
	rm -rf bin web/dist
