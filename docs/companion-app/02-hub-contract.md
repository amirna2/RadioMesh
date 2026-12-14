# RadioMesh Console — Hub Contract

**Document 2 of 4** · Contract version: **1** · Status: approved · 2026-12-13
Related: [requirements](01-requirements.md) · [technical design](03-technical-design.md) ·
[test plan](04-test-plan.md)

This is the complete specification of what a hub publishes and accepts over MQTT. Any hub that
meets it works with the console, whatever its board, operating system or IP link. A second
implementation (the Zephyr hub) is built from this document alone, and the conformance suite in
the test plan checks hubs against it.

The words **must**, **should** and **may** are used in their usual specification sense.

## 1. Transport

- MQTT 3.1.1 over TCP. Default port 1883.
- Client ID: `rm-hub-<hub>`.
- Keep-alive: 15 s. Clean session.
- `<hub>` is the hub's 4-byte RadioMesh device ID as 8 uppercase hex digits, e.g. `A1B2C3D4`.
- The hub must publish at QoS 0 or higher. It must subscribe to its command topic at QoS 1.
- Last-will: topic `radiomesh/v1/<hub>/status`, payload `{"online":false}`, retained.

## 2. Conventions

- Every payload is one JSON object, UTF-8, no trailing data.
- Device IDs and byte strings are uppercase hex strings with no separators.
- A receiver must ignore fields it does not know. A sender must not omit a field listed as
  required.
- The hub has no clock. Nothing carries a wall-clock time; the receiver timestamps on arrival.
- The topic prefix `radiomesh/v1/` carries the contract version. A change that breaks a receiver
  gets a new prefix.

## 3. Topics

| Topic | Direction | Retained | Purpose |
|---|---|---|---|
| `radiomesh/v1/<hub>/status` | hub → | yes | The hub's current state. |
| `radiomesh/v1/<hub>/rx` | hub → | no | One message per frame received from the mesh. |
| `radiomesh/v1/<hub>/inclusion` | hub → | no | Inclusion events. |
| `radiomesh/v1/<hub>/cmd` | → hub | no | Commands to the hub. |
| `radiomesh/v1/<hub>/cmd/result` | hub → | no | One result per command. |

## 4. `status`

Published on connect, whenever a field other than `up` or `wifiRssi` changes, and at least every
60 s.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `online` | bool | yes | `true` from the hub; `false` only in the last-will. |
| `contract` | int | yes | Contract version implemented. `1`. |
| `name` | string | yes | The hub's device name. |
| `fw` | string | yes | Firmware version. |
| `ip` | string | yes | The hub's IP address. |
| `wifiRssi` | int | no | WiFi signal in dBm. Omitted on a non-WiFi link. |
| `up` | int | yes | Seconds since boot. |
| `inclusion` | string | yes | `""` when closed, else the device ID inclusion is open for. |
| `dropped` | int | yes | Frames received from the mesh but not published since boot. |

```json
{"online":true,"contract":1,"name":"HubGateway","fw":"0.1.0","ip":"192.168.1.42",
 "wifiRssi":-58,"up":3512,"inclusion":"","dropped":0}
```

## 5. `rx`

One message for every frame the hub receives from the mesh, inclusion frames included. The hub
must not filter, reorder or decode.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `src` | hex(4) | yes | Source device ID. |
| `dst` | hex(4) | yes | Destination device ID. |
| `topic` | int | yes | RadioMesh topic byte, 0–255. |
| `devType` | int | yes | RadioMesh device type byte of the source. |
| `hops` | int | yes | Hop count from the packet header. |
| `lastHop` | hex(4) | yes | Last hop device ID from the packet header. |
| `fc` | int | yes | Frame counter from the packet header. |
| `rssi` | int | yes | Signal strength of the reception at the hub, dBm. |
| `snr` | number | yes | Signal-to-noise ratio of the reception at the hub, dB. |
| `len` | int | yes | Payload length in bytes. |
| `data` | hex | yes | Payload bytes as delivered to the hub application. |

`rssi` and `snr` describe the last hop into the hub. For a frame with `hops` greater than 0 they
describe the relay's link, not the source's.

`data` is the payload after the hub's own decryption. It is plaintext.

```json
{"src":"0000AB01","dst":"A1B2C3D4","topic":16,"devType":2,"hops":0,"lastHop":"0000AB01",
 "fc":240,"rssi":-71,"snr":9.5,"len":14,"data":"000000F00E744B3003F53A1F2D05"}
```

## 6. Commands

### 6.1 `cmd`

| Field | Type | Required | Meaning |
|---|---|---|---|
| `id` | string | yes | Chosen by the sender, unique per command, at most 36 characters. |
| `cmd` | string | yes | `inclusion_open` or `inclusion_close`. |
| `device` | hex(4) | for `inclusion_open` | The one device to admit. |

### 6.2 `cmd/result`

The hub must publish exactly one result for every command it receives, echoing `id`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `id` | string | yes | The command's `id`. |
| `ok` | bool | yes | Whether the command was carried out. |
| `err` | string | when `ok` is false | One of the codes below. |

| `err` | Meaning |
|---|---|
| `bad_request` | Not valid JSON, a required field is missing, or `device` is malformed. |
| `unknown_cmd` | `cmd` is not one this hub implements. |
| `busy` | `inclusion_open` while inclusion is already open. |
| `not_open` | `inclusion_close` while inclusion is closed. |
| `internal` | The hub could not carry it out. |

A command without a usable `id` cannot be answered and is ignored.

### 6.3 Semantics

- `inclusion_open` opens inclusion for exactly one device. The hub must not complete inclusion for
  any other device while it is open.
- Inclusion closes when the named device succeeds, when its handshake fails, on `inclusion_close`,
  or 300 s after it opened. The hub closes it; the sender does not need to.
- The `inclusion` field of `status` must reflect the current state within 5 s of any change.

## 7. `inclusion` events

| Field | Type | Required | Meaning |
|---|---|---|---|
| `event` | string | yes | One of the events below. |
| `device` | hex(4) | yes | The device the event concerns. |
| `reason` | string | for `failed` and `closed` | See below. |

| Event | Published when | `device` |
|---|---|---|
| `opened` | Inclusion has been opened. | The named device. |
| `request_received` | An inclusion request arrived from the named device. | The requester. |
| `rejected` | An inclusion request arrived from any other device and was not completed. | The requester. |
| `response_sent` | The hub answered the named device's request. | The named device. |
| `confirm_received` | The named device's confirmation arrived. | The named device. |
| `success` | The hub verified the confirmation and sent the final message. | The named device. |
| `failed` | The handshake with the named device failed. | The named device. |
| `closed` | Inclusion has been closed. | The named device. |

`reason` for `failed`: `verify` (the confirmation did not verify), `error` (anything else).
`reason` for `closed`: `success`, `failed`, `cancelled`, `timeout`.

Order for a successful inclusion:
`opened`, `request_received`, `response_sent`, `confirm_received`, `success`, `closed(success)`.

A hub may publish `rejected` any number of times between `opened` and `closed`. A `rejected`
device may cause the named device to have to retry; that is permitted.

`success` means the hub sent the final handshake message without error. It does not prove the
device received it. The receiver learns that from the device's first application frame on `rx`.

```json
{"event":"rejected","device":"0000AB09"}
{"event":"closed","device":"0000AB01","reason":"success"}
```

## 8. Finding the broker

- A hub **must** support a configured broker address (host and port).
- A hub **should** support discovery: when no address is configured, it browses DNS-SD on the local
  network for the service `_radiomesh._tcp` and uses the first instance's host and port.
- The backend advertises `_radiomesh._tcp` with its MQTT port.

## 9. Behavior when the broker is unreachable

- The hub must keep servicing the mesh.
- Frames received while disconnected are dropped and counted in `dropped`.
- If the broker connection is lost while inclusion is open, the hub closes inclusion. On
  reconnection its `status` shows `inclusion` as `""`.
- On reconnection the hub publishes `status` first.

## 10. Changes

| Version | Date | Change |
|---|---|---|
| 1 | 2026-12-13 | First version. |
