# RadioMesh Console — Requirements

**Document 1 of 4** · Status: approved · 2026-12-13
Related: [hub contract](02-hub-contract.md) · [technical design](03-technical-design.md) ·
[test plan](04-test-plan.md)

"RadioMesh Console" is a working name for the companion app.

## 1. Purpose

RadioMesh's only management surface today is the captive portal: one HTML page served by the hub
from its own access point. The operator must stand within WiFi range of the hub, nothing is
recorded, and the hub only knows what it has heard since boot. That is fine on a desk and unfit
for a deployment.

The console is the tool for running a cluster: bringing hubs online, provisioning devices,
watching device and network state, and confirming that devices operate as expected. It runs on a
computer at a command and control point near the covered site, and may equally be hosted in the
cloud.

## 2. Users and scenarios

- **Operator at headquarters.** Brings hubs online, registers and includes every device, and
  watches the cluster. Uses the console in a browser.
- **Field operator.** Places already-provisioned devices for coverage. Has no tool in hand; gets
  placement feedback from headquarters.
- **Integrator.** Consumes the cluster's data in another application through MQTT, without the
  console's involvement.

Scenarios used to test the requirements, not to specialize them: air-quality monitoring across
city neighborhoods (several clusters of 15–20 devices, one hub each), rainforest monitoring, and a
disaster-recovery operation with a local headquarters.

## 3. Assumptions

- A1. Devices arrive at headquarters flashed with production-ready firmware. The console validates
  that devices operate, not that their software is correct.
- A2. The hub has an IP link to the backend. Which kind (WiFi, Ethernet, cellular) does not matter
  to the console. This version implements WiFi.
- A3. This version runs on a trusted local network. See §7.
- A4. A cluster is one hub and up to about 20 devices, the size RadioMesh routing is designed for.

## 4. Functional requirements

Each requirement has an identifier, a statement, and acceptance criteria (AC). Timings are upper
bounds on a healthy local network.

### 4.1 Bringing a hub online

**REQ-01 Setup mode.** A hub with no stored network settings starts a WiFi access point named
`RadioMesh-Hub-XXXX`, where `XXXX` is the last four hex digits of its device ID.
- AC1. After a first flash or a factory reset, the access point is visible within 10 s of boot.
- AC2. If the board has a display, it shows the access point name.

**REQ-02 Setup page.** An operator who joins the setup access point gets a page to choose a WiFi
network from a scan or type its name, enter its password, and optionally enter a backend address.
- AC1. The page lists the networks the hub can see.
- AC2. Saving stores the settings and the hub leaves setup mode without further action.
- AC3. A wrong password does not strand the hub: after 60 s without joining, it returns to setup
  mode.

**REQ-03 Unattended reconnection.** Stored settings survive power loss. The hub rejoins the WiFi
network and the backend without operator action.
- AC1. After a power cycle, the hub is shown online in the console within 60 s.
- AC2. After the WiFi network or the backend goes away and returns, the hub is shown online
  within 60 s of its return.

**REQ-04 Returning to setup mode.** Pressing the board's user button for 3 s while the hub is
running returns it to setup mode. A factory reset does the same.
- AC1. After a 3 s press, the setup access point is visible within 10 s.
- AC2. Mesh keys and inclusion state are unchanged by the button press.

**REQ-05 Finding the backend.** With no backend address entered, the hub finds the backend on the
local network by itself. An entered address takes precedence.
- AC1. With the backend running on the same network and no address entered, the hub comes online.
- AC2. With an address entered, the hub connects to that address even if another backend is
  discoverable.

**REQ-06 Hub status.** The console lists every hub that has ever connected, with: name, device ID,
online or offline, firmware version, IP address, WiFi signal, and whether inclusion is open.
- AC1. A hub that connects appears within 5 s.
- AC2. A hub that loses power is shown offline within 30 s.

**REQ-07 Hub naming.** The operator can name a hub. The name persists.

### 4.2 Device identity

**REQ-08 Chip-derived IDs.** The hub gateway firmware and the node firmware derive their 4-byte
mesh ID from the chip, and print it on the serial port at boot.
- AC1. The same firmware image flashed on two boards yields two different IDs.
- AC2. The ID is stable across power cycles and reflashing.

### 4.3 Provisioning

**REQ-09 Registering a device.** Before a device can be included, the operator registers it under a
hub: device ID (8 hex digits, typed or entered by a scanner that types), name, a note on where it
is going, expected reporting interval, and an optional serial number.
- AC1. An ID that is not 8 hex digits is refused with a message.
- AC2. An ID already registered is refused with a message.
- AC3. The device is listed as **registered**.

**REQ-10 Including a registered device.** The operator starts inclusion for one registered device.
The console shows each step of the handshake as it happens.
- AC1. With the device powered next to the hub, it reaches **joined** without further action.
- AC2. Each step appears in the console within 2 s of the hub observing it.

**REQ-11 Only the named device joins.** While inclusion is open for one device, no other device
completes inclusion.
- AC1. With two unincluded devices powered and one registered and named, only that one reaches
  **joined**.
- AC2. The other device's attempt is shown in the console as **rejected**, with its ID.
- AC3. After its timeout the other device reports itself not included and sends no application
  frames.

Limit accepted for this version: see §7, S3.

**REQ-12 Inclusion always ends.** Inclusion closes on success, on failure, when the operator
cancels, or after 5 minutes.
- AC1. In each of the four cases the hub's status shows inclusion closed within 5 s.

**REQ-13 Editing the registry.** The operator can change a device's name, note, interval and serial
number, and can remove a device from the registry.
- AC1. Removing a device does not affect the mesh. If the device still transmits it reappears as
  **unknown** (REQ-18).

### 4.4 Validation and monitoring

**REQ-14 Device states.** Every device is in exactly one state:

| State | Meaning |
|---|---|
| registered | In the registry, not yet included. |
| joined | The hub completed inclusion; no application frame received yet. |
| ok | Application frames are arriving within the expected interval. |
| quiet | Nothing heard for three expected intervals. |
| unknown | Frames are arriving from an ID that is not in the registry. |

- AC1. A device moves from **joined** to **ok** on its first application frame.
- AC2. A device moves from **ok** to **quiet** within one interval after three intervals of
  silence, and back to **ok** on its next frame.

**REQ-15 Link data.** For every device that has been heard the console shows: time last heard,
signal strength (RSSI), signal-to-noise ratio, hop count, last hop ID, last frame counter, and the
number of missed frames out of frames expected.
- AC1. Missed frames are derived from gaps in the frame counter. A counter that goes backwards is
  treated as a device restart, not as loss.
- AC2. For a device heard through a relay, the console states that signal values describe the
  last hop, not the device's own link.

**REQ-16 Live updates.** The console reflects a received frame within 2 s, without a page reload.

**REQ-17 Recent frames.** For each device the console shows its most recent frames: arrival time,
topic, frame counter, hops, signal, size, and the payload as raw hex.
- AC1. The 100 most recent frames of a device are viewable.

**REQ-18 Unknown devices.** A frame from an ID not in the registry is shown, never dropped. The
operator can add that ID to the registry.
- AC1. After being added, the device is in state **ok** and its earlier frames are kept.

**REQ-19 Open stream.** Everything a hub reports is available to any MQTT client connected to the
backend's broker, in the format given in the hub contract.
- AC1. A stock MQTT client subscribed to `radiomesh/#` receives every frame the console shows.

**REQ-20 Persistence.** Hubs, the registry, frames and inclusion history survive a backend restart.

**REQ-21 Several hubs.** The console handles more than one hub at a time. Each device belongs to
the hub it was registered under.
- AC1. With two hubs connected, each hub's devices and frames are shown under that hub only.

## 5. Non-functional requirements

**NFR-01 No internet.** Every requirement in §4 is met with no internet connection and no account
with any outside service.

**NFR-02 One program.** The backend, the MQTT broker and the web app are one executable with no
other service to install. It runs on macOS and Linux, x86-64 and arm64 (Raspberry Pi).

**NFR-03 Library untouched.** Nothing under `src/` in the RadioMesh repository changes. The mesh
protocol, the inclusion protocol, the packet format and the public API stay as they are.

**NFR-04 Supported hubs.** The hub gateway firmware builds with zero compiler warnings for Heltec
WiFi LoRa 32 V3 and Seeed XIAO ESP32S3, and meets §4 on both.

**NFR-05 Versioned contract.** The hub contract carries a version, and a hub reports which version
it implements.

**NFR-06 The mesh comes first.** The hub keeps receiving and relaying mesh traffic when WiFi or the
backend is unavailable. Frames received while the backend is unreachable are dropped, not
buffered, and the number dropped is reported when the hub reconnects.

**NFR-07 Capacity.** With 2 hubs of 20 devices each, every device sending one frame per 10 s, the
backend records every frame for 1 hour and the console stays responsive (REQ-16 still holds).

**NFR-08 Bounded storage.** The backend keeps the most recent 5,000 frames per device and discards
older ones.

## 6. Out of scope for this version

- Decoding payloads into named values. Planned as decoder plugins, in the style of The Things
  Network payload formatters.
- A Zephyr hub. It will implement the same hub contract once Zephyr WiFi support lands.
- Commands to devices (configuration, ping, firmware update).
- Charts, alerts, notifications, maps, placement planning.
- Sticker and QR label printing, and mapping an independent label identifier to a chip ID.
- Removing a device from the mesh. Removing it from the registry is REQ-13.
- Packaging for cloud hosting. Nothing may prevent it; it is not built or tested here.

## 7. Security position for this version

Stated so it is a decision, not an omission.

- **S1. Trusted network.** No console login, no broker authentication, no TLS, no authentication on
  the hub's setup page.
- **S2. Plaintext stream.** The hub delivers payloads already decrypted, so the MQTT stream carries
  plaintext. Mesh encryption ends at the hub. Anyone on the local network can read the stream.
- **S3. Inclusion gate is not attacker-proof.** REQ-11 is enforced by the hub gateway aborting the
  handshake, not by the library refusing the request. The unwanted device has by then received a
  response containing the network key, encrypted to its own public key. Stock firmware discards
  it. Modified firmware could keep it. Device IDs are also sent in the clear and can be claimed by
  any device.

Closing S1–S3 is later work and the maintainer's decision. S3 in particular needs either a check
inside the library or binding a device's label to its public key.

## 8. Anti-goals

These would make the result a failure even if it works:

- Needing internet access, a cloud account, or a stack of services to run.
- Putting knowledge of sensors or payload layouts into hub firmware.
- Changing the RadioMesh library (NFR-03).
- Console behavior that depends on which board or which kind of IP link a hub uses.

## 9. Glossary

- **Hub** — the RadioMesh device of type HUB in a cluster; here also the bridge to the backend.
- **Device / node** — a RadioMesh device of type STANDARD.
- **Backend** — the console's server program: broker, store, and web server.
- **Inclusion** — RadioMesh's four-message handshake by which a device joins a cluster and
  receives the network key.
- **Frame** — one RadioMesh packet as received by the hub.
- **Frame counter** — the 4-byte per-device sequence number in the packet header.
