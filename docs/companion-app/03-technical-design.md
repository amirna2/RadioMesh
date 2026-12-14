# RadioMesh Console — Technical Design

**Document 3 of 4** · Status: approved · 2026-12-13
Related: [requirements](01-requirements.md) · [hub contract](02-hub-contract.md) ·
[test plan](04-test-plan.md)

This document says what the parts are, what each one owns, and how they behave. It does not
repeat the hub contract; it refers to it.

## 1. System overview

```
                         hub contract (MQTT)
 nodes ~~LoRa~~ [ hub gateway ] ───────────────> [ backend ] ──HTTP + WebSocket──> [ web app ]
                  firmware                        broker │ ingest │ store │ api      in a browser
                                                     ^
                                                     └── other MQTT clients (integrators)
 [ mock hub ] ──────────────────────────────────────┘
```

| Part | Owns | Does not own |
|---|---|---|
| **Hub gateway firmware** | WiFi setup, the MQTT connection, publishing what the mesh delivers, carrying out hub commands, the inclusion gate. | Any knowledge of the registry, device names, or payload meaning. |
| **Backend** | The broker, the registry, frame history, device state, the console's API. | Any knowledge of boards or of the mesh protocol beyond the hub contract. |
| **Web app** | Presentation and operator actions. | State. Everything it shows comes from the backend. |
| **Mock hub** | A stand-in that speaks the hub contract and plays a hub with its devices, for development and tests. See §5. | Any code shared with the backend. |

The hub contract is the only coupling between firmware and backend. Each side is built and tested
against the contract, not against the other.

## 2. Hub gateway firmware

A new Arduino example, `examples/HubGateway/`, for Heltec WiFi LoRa 32 V3 and Seeed XIAO ESP32S3.
It uses the RadioMesh public API only (NFR-03).

### 2.1 Modules

The gateway is split in two so that its logic can be tested on a computer.

**Gateway core** — plain C++17 with no Arduino, WiFi or MQTT includes. It talks to the library
only through `IDevice` and to the outside world through three small interfaces the shell
implements. It compiles and runs on a host.

| Module | Responsibility |
|---|---|
| `GatewayStateMachine` | The top-level states and transitions (§2.2). |
| `FrameQueue` | A fixed-size queue between the mesh receive callback and the broker. |
| `InclusionGate` | Opens and closes inclusion for one named device and produces inclusion events (REQ-10 to REQ-12). |
| `ContractCodec` | Builds and parses the hub contract's JSON messages. |
| `IBrokerLink`, `INetworkLink`, `ISettingsStore` | What the core needs from the shell: publish and receive, network up or down, read and write settings. |

**Arduino shell** — the board-specific part. Thin by design: it holds no decisions.

| Module | Responsibility |
|---|---|
| `HubGateway.ino` | Builds the device, wires core to shell, runs the loop. |
| `GatewayIdentity` | Derives the device ID from the chip (REQ-08). |
| `GatewaySettings` | `ISettingsStore` on `IByteStorage`. |
| `WifiLink` | `INetworkLink` on `IWifiConnector`; broker discovery by mDNS. |
| `MqttLink` | `IBrokerLink` on PubSubClient. |
| `SetupPortal` | The setup access point and page (REQ-01, REQ-02), on `IWifiAccessPoint` and `IDevicePortal`. |

File and class names follow the repository's PascalCase convention. A Zephyr hub later reuses the
gateway core unchanged and supplies its own shell.

### 2.2 Top-level state machine

```
            no settings stored, or long press, or factory reset
   BOOT ───────────────────────────────────────────────┐
     │ settings stored                                   v
     v                                              ┌─────────┐
 ┌──────────────┐   60 s without joining,           │  SETUP  │  access point + setup page
 │ WIFI_JOINING │──── first attempt after setup ───>│         │
 └──────┬───────┘                                   └────┬────┘
        │ joined                                         │ settings saved
        v                                                v
 ┌────────────────┐                                   restart
 │ BROKER_FINDING │  configured address, else DNS-SD
 └──────┬─────────┘
        │ found
        v
 ┌───────────────────┐   connection lost    ┌──────────────┐
 │ BROKER_CONNECTING │<─────────────────────│    ONLINE    │
 └──────┬────────────┘                      └──────────────┘
        │ connected, status published              ^
        └───────────────────────────────────────────┘
   WiFi lost in any state below SETUP  ──> WIFI_JOINING
```

- Leaving `SETUP` is done by storing the settings and restarting. The hub is never an access point
  and a WiFi client at the same time, which keeps the two WiFi modes from interfering.
- The mesh is serviced (`device->run()`) in every state, `SETUP` included (NFR-06).
- A wrong password is told apart from a network that is temporarily away by a stored
  "never joined yet" flag: only a hub that has never joined with these settings falls back to
  `SETUP` after 60 s (REQ-02 AC3). After a first success it retries forever (REQ-03).
- Reconnection uses a fixed 5 s retry for WiFi and for the broker.
- Long press is detected in the loop by polling the user button; 3 s held returns to `SETUP`
  (REQ-04) by clearing the "settings valid" flag and restarting. Mesh keys are in other storage
  keys and are not touched.

### 2.3 From mesh to broker

```
 LoRa frame ──> RadioMesh ──> receive callback ──> FrameQueue ──> loop ──> IBrokerLink ──> rx
                                     │
                                     └──> InclusionGate (inclusion topics only)
```

- The receive callback is a plain function pointer with no context argument, so the gateway's
  modules are file-level objects the callback can reach.
- The callback copies the header fields, signal values (`IRadio::getRSSI()`, `getSNR()`) and
  payload into `FrameQueue` and returns. It does not publish.
- The loop drains the queue to the broker link. If the queue is full or the broker is not connected,
  the frame is dropped and the `dropped` counter in `status` increases (NFR-06).
- Queue size: 16 frames. MQTT buffer: 1024 bytes, enough for a 255-byte payload as hex plus
  fields.
- The callback is also called with a null packet on a receive error. That is not published as a
  frame; see §2.4.

### 2.4 The inclusion gate

The library answers any inclusion request while inclusion is open, and the application's callback
sees the request only after the response has gone out. The gate therefore works by aborting the
handshake before it completes.

```
 IDLE ── inclusion_open(D) ──> OPEN(D) ── request from D ──> HANDSHAKE(D)
   ^                             │  ^                             │
   │                             │  └── request from X ≠ D:       │ confirm from D, then one
   │                             │      enableInclusionMode(false) │ loop pass with no error
   │                             │      publish rejected(X)        v
   │                             │      reopen for D           publish success
   │                             │                                 │
   └──── close: cancel, 300 s timeout, failure, success ───────────┘
```

- **Open:** `enableInclusionMode(true)` then `sendInclusionOpen()`. Publish `opened`.
- **Request from the named device:** publish `request_received`, then `response_sent` if no error
  callback follows.
- **Request from any other device:** call `enableInclusionMode(false)`. This resets the library's
  handshake state, so that device's confirmation is ignored and the final message is never sent;
  the device returns to not-included after its own 60 s timeout. Publish `rejected`. Then reopen
  for the named device.
- **Confirmation:** the callback fires before the library has verified it. A failed verification
  arrives as a further callback with a null packet. The gate publishes `confirm_received`
  immediately and `success` only after the next loop pass has completed without that error;
  otherwise `failed(verify)`.
- **Close:** always explicit, by `enableInclusionMode(false)`. The library does not close
  inclusion after a success, and its 60 s timeout applies per handshake step, not per session.
  The gate keeps its own 300 s session timer.
- If the broker connection is lost while open, the gate closes.

### 2.5 Settings storage

`IByteStorage` is one 1024-byte EEPROM region shared with the mesh keys and inclusion state.

| Key | Content | Max size |
|---|---|---|
| `gw.ssid` | WiFi network name | 32 bytes |
| `gw.pass` | WiFi password | 63 bytes |
| `gw.broker` | `host:port`, empty for discovery | 64 bytes |
| `gw.flags` | bit 0: settings valid; bit 1: has joined at least once | 1 byte |

`factoryReset()` clears the whole region, these keys included, so a factory-reset hub starts in
`SETUP`. That is intended (REQ-04).

### 2.6 Identity

The device ID is the low 4 bytes of the chip's factory MAC address. The node example gets the same
derivation. The two share a small header so the rule exists once.

Two boards could in principle derive the same 4 bytes. The registry refuses a duplicate ID
(REQ-09 AC2), which is where a collision would surface.

### 2.7 Dependencies added to the example

`PubSubClient` (MQTT), `ArduinoJson` (already used by `MiniHub`), and the ESP32 core's mDNS
library. None is added to the RadioMesh library itself.

## 3. Backend

One Go program. Working name `rmconsole`.

### 3.1 Packages

| Package | Responsibility |
|---|---|
| `cmd/rmconsole` | Flags, wiring, start-up and shutdown. |
| `broker` | The embedded MQTT broker (mochi-mqtt) and a hook that hands every published message to `ingest`. |
| `contract` | Go types, parsing and validation for every hub contract message. The only place that knows the JSON. |
| `ingest` | Turns contract messages into store updates and live events. |
| `store` | SQLite access (pure-Go driver). |
| `state` | Device state rules: joined, ok, quiet, unknown; loss counting. Pure functions, no I/O. |
| `api` | HTTP JSON API, the WebSocket, and the embedded web app files. |
| `discovery` | Advertises `_radiomesh._tcp` by mDNS. |

`contract` and `state` have no dependencies on the rest, which is what makes them easy to test.

### 3.2 Data model

```
hubs                      devices                         frames
────                      ───────                         ──────
id          PK (hex)      hub_id      FK  ┐ PK            id          PK
name                      id          hex ┘               hub_id, device_id
contract, fw, ip          name, note, serial              received_at
wifi_rssi, uptime         interval_s                      topic, dev_type, hops, last_hop
inclusion                 registered  bool                fc, rssi, snr, len, data
dropped                   included_at                     index (hub_id, device_id, id)
online, last_seen         last_heard, last_fc
                          rssi, snr, hops, last_hop      inclusion_events
                          frames_seen, frames_missed      ────────────────
                          first_app_frame_at              id PK, hub_id, device_id
                                                          at, event, reason
```

- A device row with `registered = false` is an unknown device (REQ-18). Adding it to the registry
  sets the flag; its frames are already there.
- The state of a device is not stored. It is derived by `state` from the row and the current time,
  so there is no stored state to fall out of date.
- After inserting a frame, `ingest` deletes that device's frames beyond the newest 5,000
  (NFR-08).

### 3.3 Device state rules

Evaluated in this order:

1. `registered` false → **unknown**.
2. `included_at` empty → **registered**.
3. `first_app_frame_at` empty → **joined**.
4. now − `last_heard` > 3 × `interval_s` → **quiet**.
5. otherwise → **ok**.

An application frame is one whose topic is outside RadioMesh's reserved range (0x00–0x0F).

Loss counting, per frame, with `fc` the new counter and `last` the stored one:

- `fc` > `last`: `frames_missed` += `fc` − `last` − 1.
- `fc` ≤ `last`: device restart; no loss counted.
- In both cases `frames_seen` += 1 and `last_fc` = `fc`.

Inclusion frames also advance the counter, so they are included in the count.

Known limit: a node increments its counter before it attempts to send, so a send that fails on the
node is indistinguishable from a frame lost in the air. The console labels the figure "missed",
not "lost in the air".

A ticker re-evaluates states once a second and emits a live event for any device whose state
changed, which is how **quiet** appears without a frame arriving.

### 3.4 Console API

HTTP, JSON, under `/api/v1`.

| Method and path | Purpose | Requirement |
|---|---|---|
| `GET /hubs` | List hubs. | REQ-06 |
| `PATCH /hubs/{hub}` | Rename a hub. | REQ-07 |
| `GET /hubs/{hub}/devices` | List devices with state and link data. | REQ-14, REQ-15 |
| `POST /hubs/{hub}/devices` | Register a device, or adopt an unknown one. | REQ-09, REQ-18 |
| `PATCH /hubs/{hub}/devices/{id}` | Edit a device. | REQ-13 |
| `DELETE /hubs/{hub}/devices/{id}` | Remove from the registry. | REQ-13 |
| `GET /hubs/{hub}/devices/{id}/frames?limit=100` | Recent frames. | REQ-17 |
| `POST /hubs/{hub}/inclusion` | Body `{device}`. Open inclusion. | REQ-10 |
| `DELETE /hubs/{hub}/inclusion` | Cancel inclusion. | REQ-12 |
| `GET /events` (WebSocket) | Live events. | REQ-16 |

Live events: `hub` (a hub row changed), `device` (a device row or state changed), `frame` (a frame
arrived), `inclusion` (an inclusion event). Each carries the full new object, so the web app
replaces what it has and never computes state itself.

A command to a hub is published on its `cmd` topic with a new `id`. The API call returns when the
matching `cmd/result` arrives or after 5 s, whichever is first, and reports a timeout as an error.

Errors use ordinary HTTP status codes with a body `{error, message}`.

### 3.5 Configuration

Flags with defaults: `--http :8080`, `--mqtt :1883`, `--data ./rmconsole-data`,
`--no-discovery`. No configuration file.

## 4. Web app

React with TypeScript, built with Vite, embedded in the backend executable.

- Three views: hubs, a hub's devices, one device's recent frames. Inclusion is a panel on the
  device row that lists events as they arrive.
- On load it fetches by HTTP, then applies live events from the WebSocket. On a WebSocket
  reconnect it fetches again.
- No client-side routing library and no state library unless a view proves to need one.

```
Hubs
  ● Bench hub   A1B2C3D4   online   192.168.1.42   fw 0.1.0   Wi-Fi -58 dBm   [Register device]

Devices — Bench hub
  Name        ID         State        Last heard   RSSI      SNR    Hops  Missed
  Leaf-01     0000AB01   ok           12 s ago     -71 dBm   9.5    0     0 / 240
  Leaf-02     0000AB02   quiet        6 min ago    -98 dBm   -4.0   1     7 / 198     via 0000AB01
  Leaf-03     0000AB03   registered   –                                                [Include]
  (unknown)   0000AB09   unknown      3 s ago      -64 dBm   11.0   0     –            [Add]

Leaf-01 — recent frames
  12:04:31   topic 0x10   fc 240   hops 0   -71 dBm   14 bytes   000000F00E744B3003F53A1F2D05
```

## 5. Mock hub and test tooling

Written in Python, separate from the backend's Go code on purpose: the mock is a second,
independent reading of the hub contract, so a misreading in the backend cannot hide behind a
shared implementation.

| Tool | What it is |
|---|---|
| `mockhub` | Plays one or more hubs over MQTT. Each mock hub has simulated devices behind it that send frames, ask to join, go silent, restart, or arrive through a relay. It answers commands and produces inclusion events exactly as the contract requires. |
| Scenario files | Short declarative scripts: a list of steps (register a device, power a device on, open inclusion, unplug the hub) and expectations (device reaches **joined**, a `rejected` event appears). |
| Scenario runner | Runs a scenario against the mock hub unattended, or against real boards by prompting for each physical step. |
| Conformance suite | Checks any hub, mock or real, against the hub contract. |

There is no separate mock leaf. The backend only ever sees what a hub publishes, so simulated
devices live inside the mock hub. The ordering and loss cases between a real leaf and a real hub
(a foreign device asks first, a confirmation fails, the final message is lost) are exercised in
the host tests of the gateway core, which feed `InclusionGate` those sequences through a fake
`IDevice`.

**Sim to real.** The same scenario file is run twice: against the mock hub, then against boards. A
different outcome means the mock's model of the hub is wrong, and the mock is corrected. The mock
is calibrated by hardware, not trusted in place of it.

## 6. Sequences

### 6.1 Bringing a hub online

```
 operator          hub                         backend                web app
    │  flash        │                             │                      │
    │──────────────>│ SETUP: access point up      │                      │
    │  join AP, enter WiFi                         │                      │
    │──────────────>│ store, restart              │                      │
    │               │ join WiFi                   │                      │
    │               │ browse _radiomesh._tcp ────>│ (mDNS answer)        │
    │               │ MQTT connect ──────────────>│                      │
    │               │ status {online:true} ──────>│ upsert hub ─────────>│ hub appears
```

### 6.2 Including a device

```
 operator   web app        backend              hub                    device D     device X
    │ register D │            │                   │                       │            │
    │───────────>│ POST devices                   │                       │            │
    │ Include    │            │                   │                       │            │
    │───────────>│ POST inclusion ─ cmd open(D) ─>│ open, broadcast ─────>│───────────>│
    │            │<───────────│<── result ok ─────│                       │            │
    │            │<─ opened ──│<── opened ────────│                       │            │
    │            │            │                   │<── request ───────────────────────│
    │            │<─ rejected(X) ─────────────────│ close, reopen for D   │            │
    │            │            │                   │<── request ───────────│            │
    │            │<─ request_received, response_sent                      │            │
    │            │            │                   │<── confirm ───────────│            │
    │            │<─ confirm_received, success ───│── final message ─────>│            │
    │            │<─ closed(success)              │ close                 │            │
    │            │  D: joined │                   │                       │            │
    │            │            │<── rx (app frame from D) ─────────────────│            │
    │            │  D: ok     │                   │                       │            │
```

## 7. Failure handling

| Failure | Behavior |
|---|---|
| WiFi away | Hub retries every 5 s; mesh keeps running; frames dropped and counted. |
| Broker away | Same. Console shows the hub offline through the last-will. |
| Backend restarts | Hubs reconnect and republish `status`. Store is on disk (REQ-20). |
| Command gets no result | API call fails after 5 s with a timeout error; the operator can retry. |
| Malformed message from a hub | `contract` rejects it; `ingest` logs and counts it; nothing is stored. |
| Hub loses the broker during inclusion | Hub closes inclusion (contract §9). Console shows it closed on reconnect. |
| Named device never asks | Hub closes after 300 s with `closed(timeout)`. |
| Browser loses the WebSocket | Web app reconnects and fetches again. |

## 8. Risks to retire

These are assumptions this design rests on. They are checked on real boards in the real track:
R2–R6 when the Arduino shell is started, R1 before real provisioning. Until then the mock hub and
the fake `IDevice` follow the library's code (`InclusionController.cpp`), and are corrected from
board logs when R1 is checked. A failed R1 would change the gateway's gate and the `rejected`
event; the backend and web app depend only on the contract's events.

| # | Assumption | If false |
|---|---|---|
| R1 | Closing inclusion on a foreign request stops that device from being included, on real hardware, every time. | REQ-11 cannot be met without a library change; goes back to the maintainer. |
| R2 | `IWifiConnector::connect(ssid, password)` works with settings supplied at run time, on a device built without compile-time WiFi settings. | The gateway drives WiFi through the ESP32 core directly. |
| R3 | The setup page can be served through the existing `IDevicePortal`, and the hub can restart cleanly from access point into client mode. | The gateway serves its own minimal page. |
| R4 | RadioMesh, WiFi, PubSubClient and ArduinoJson fit in flash and RAM on both boards. | Reduce buffers; drop ArduinoJson for hand-built JSON. |
| R5 | WiFi settings fit in the EEPROM region beside keys and inclusion state. | Store them in the ESP32's own preferences storage. |
| R6 | The XIAO development board's display and user button are usable from the example. | Display and button support is Heltec-only for this version; XIAO uses serial and factory reset. |

## 9. Decision log

| # | Decision | Why | By |
|---|---|---|---|
| D1 | Hub talks to the backend over MQTT; the broker is embedded in the backend. | Proven; open stream for integrators; runs at the edge or in the cloud. | Maintainer |
| D2 | Backend in Go. | Maintainer's preference; one executable. | Maintainer |
| D3 | All provisioning at headquarters; no field tool. | Field operators only place devices. | Maintainer |
| D4 | Register first; only the named device is included. | The backend must know a device before it joins. | Maintainer |
| D5 | No change to the RadioMesh library. | Limits the blast radius; inclusion has outside users. | Maintainer |
| D6 | Validation is about the link, not readings. Payloads are opaque. | Keeps the console an admin tool and the library a transport. | Maintainer |
| D7 | Device IDs derived from the chip; label carries that ID. | One firmware image; no mapping to maintain. | Maintainer |
| D8 | Inclusion gate implemented by aborting the handshake. | The only way to meet D4 within D5. | Design |
| D9 | Hub never access point and client at once; restart between. | Simplest reliable transition. | Design |
| D10 | Device state derived, not stored. | Cannot go stale. | Design |
| D11 | Contract version in the topic prefix. | A breaking change cannot be half-understood. | Design |
| D12 | React web app, embedded in the executable. | Common, and keeps NFR-02. | Design |
| D13 | Behavioral mock hub; no mock leaf; no RadioMesh-on-host. | Validates hub ← broker → backend ↔ web app quickly, with no library change. | Maintainer |
| D14 | Mock hub and test tooling in Python. | Independent reading of the contract; one language for all black-box tests. | Maintainer |
| D15 | Gateway logic in a host-testable core, board code in a thin shell. | The real gate code is tested without hardware; the Zephyr hub reuses the core. | Design |
| D16 | Build and prove the console against the mock first, then bring up real hubs scenario by scenario. | Speeds up implementation and concentrates effort on provisioning. | Maintainer |
| D17 | The console's code lives in this repository under `console/`, excluded from the published PlatformIO package. | Contract, mock hub, hub example and conformance suite change together in one commit. | Maintainer |
