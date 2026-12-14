# RadioMesh Console: build, test and run.
# Run from the repository root with `make -C console <target>`.
# Needs Go, Node (npm) and uv.

BIN     := bin/rmconsole
WEBDIST := backend/internal/api/webdist

.PHONY: build web test test-go test-py run clean

# The web app is embedded in the executable, so it is built first.
build: web
	cd backend && go vet ./... && go build -o ../$(BIN) ./cmd/rmconsole

web: web/node_modules
	cd web && npm run build
	touch $(WEBDIST)/.gitkeep

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci --no-audit --no-fund
	touch web/node_modules

test: test-go test-py

test-go:
	cd backend && go vet ./... && go test ./...

# The Python tests start bin/rmconsole themselves; run `make build` first.
test-py:
	cd tests && uv run playwright install chromium && uv run pytest

# Pass flags with ARGS, e.g. make run ARGS="--http :8090"
run: build
	$(BIN) $(ARGS)

clean:
	rm -rf bin web/node_modules
	find $(WEBDIST) -mindepth 1 ! -name .gitkeep -delete
