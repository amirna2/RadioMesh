# RadioMesh Console

The console is a web app for managing a RadioMesh cluster from one computer near the site: it
shows the hubs that are connected and the frames they receive from the mesh, live. It is one
program, `rmconsole`, holding an MQTT broker for hubs, a database and the web app, and it needs no
internet access.

Requirements, the hub contract, the technical design and the test plan are in
[`docs/companion-app/`](../docs/companion-app/).

This directory is not part of the RadioMesh library package.

## What you need

- Go 1.25 or newer
- Node 22 or newer, with npm
- [uv](https://docs.astral.sh/uv/) (for the mock hub and the tests)

## Build and run

From the repository root:

```sh
make -C console build     # builds the web app, then console/bin/rmconsole
make -C console run       # builds, then starts it
```

Then open <http://localhost:8080>. The console prints the addresses it is listening on when it
starts; if it does not print them, it did not start.

| Flag | Default | Meaning |
|---|---|---|
| `--http` | `:8080` | Address of the web app and HTTP API. |
| `--mqtt` | `:1883` | Address of the MQTT broker hubs connect to. |
| `--data` | `./rmconsole-data` | Directory for the console's data. |

If another program already uses port 8080 or 1883, the console says so and stops. Give it another
address, and point the mock hub at the same MQTT port:

```sh
make -C console run ARGS="--http :8090 --mqtt :1884"
uv run python -m mockhub --port 1884 --hub A1B2C3D4 --devices 3 --interval 2   # in console/tests
```

## Try it without hardware

With the console running, start a mock hub in a second terminal:

```sh
cd console/tests
uv run python -m mockhub --hub A1B2C3D4 --devices 3 --interval 2
```

The hub appears online and frames arrive every two seconds. Ctrl-C stops the mock cleanly. To see
the hub go offline the way a power cut would show it, end the mock with `kill -9` instead.

Any MQTT client can read the same stream:

```sh
mosquitto_sub -h localhost -t 'radiomesh/#' -v
```

## Test

```sh
make -C console build test
```

| Suite | Where | What it checks |
|---|---|---|
| Go unit tests | `backend/internal/` | Contract parsing, store, ingest, broker, API. |
| Conformance (`CT-*`) | `tests/conformance/` | A hub against the hub contract. |
| System (`IT-*`) | `tests/system/` | The running backend through its API, WebSocket and broker. |
| Browser (`E2E-*`) | `tests/e2e/` | The web app in a real browser. |
| Scenarios | `tests/scenarios/` | Step-by-step runs written as YAML files. |

The Python tests start `console/bin/rmconsole` themselves on free ports, so build first. The
browser tests download a test browser on the first run.

The mock hub is written from the hub contract alone and shares no code with the backend.

### Against a real hub

The conformance tests and the scenarios also run against a real hub connected to a running
console:

```sh
cd console/tests
RM_HUB_ID=A1B2C3D4 RM_MQTT_HOST=127.0.0.1 RM_MQTT_PORT=1883 uv run pytest conformance
uv run python -m scenarios.runner scenarios/m1_frames_live.yaml --target real
```

With `--target real` the runner tells you when to power a hub or a device on or off and waits for
Enter.

## Layout

```
console/
  backend/    the Go program (cmd/rmconsole and internal packages)
  web/        the web app (React, TypeScript, Vite); built into the executable
  tests/      the mock hub and the Python tests
```

To work on the web app with hot reload, run `rmconsole` on its default port and, in `web/`,
`npm run dev`.
