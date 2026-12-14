# RadioMesh Console: build, test and run.
# Run from the repository root with `make -C console <target>`.

BIN := bin/rmconsole

.PHONY: build test test-go run clean

build:
	cd backend && go vet ./... && go build -o ../$(BIN) ./cmd/rmconsole

test: test-go

test-go:
	cd backend && go vet ./... && go test ./...

run: build
	$(BIN)

clean:
	rm -rf bin
