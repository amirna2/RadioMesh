# RadioMesh Console — Test Plan

**Document 4 of 4** · Status: approved · 2026-12-13
Related: [requirements](01-requirements.md) · [hub contract](02-hub-contract.md) ·
[technical design](03-technical-design.md)

This document says how each requirement is verified, at which level, and what "passed" means.

## 1. Approach

- Every acceptance criterion in the requirements maps to at least one test (§4).
- Tests are written before or with the code they verify, and run on every change.
- **Mock first, then real.** The console is built and proven against a mock hub. Real hubs are
  then brought up by rerunning the same scenarios on boards. Hardware is reserved for what only
  hardware can show: radio behavior, WiFi behavior, and the boards themselves.
- The hub contract is tested once, by one suite, against every hub: the mock, the Arduino hub,
  and later the Zephyr hub.
- Everything outside the Go program is tested in Python, as a black box.

## 2. Test levels

| Level | What it exercises | Written in | Runs against | Automated |
|---|---|---|---|---|
| **L1 Backend unit** | `contract` parsing and validation; `state` rules and loss counting; `store` queries; API handlers. | Go | Go code alone. | Yes |
| **L1 Gateway core** | `InclusionGate`, `FrameQueue`, `GatewayStateMachine`, `ContractCodec`, driven through a fake `IDevice` and fake links. | C++ (Unity, PlatformIO native) | The gateway core on a host. | Yes |
| **L2 Contract conformance** | Every rule of the hub contract. | Python | Any hub: the mock unattended, a real hub with prompts. | Yes on the mock |
| **L3 System scenarios** | Scenario files run through mock hub, broker, backend, API and WebSocket. | Python | The backend executable + mock hub. | Yes |
| **L4 Console end-to-end** | Operator flows in a real browser. | Python (Playwright) | The backend executable + mock hub + browser. | Yes |
| **L5 Sim to real** | The same scenario files and the hardware checklist on real boards. | Python runner + checklist | Hub + nodes + backend + browser. | Prompted |
| **Build gate** | Hub gateway firmware compiles with zero warnings for both boards; library builds and examples still pass. | PlatformIO | — | Yes |

L1–L4 and the build gate run on every change. L2 on a real hub and L5 run at the end of each
real-track milestone, and in full before release.

### 2.1 The mock hub

`mockhub` plays one or more hubs over MQTT, each with simulated devices behind it.

- Device behaviors: periodic frames, frame loss (skipped counters), restart (counter reset), going
  silent, arriving through a relay (`hops` > 0), asking to join, asking to join when not the named
  device, failing its confirmation.
- Hub behaviors: answering commands, inclusion with every event and close reason, disconnecting
  without warning, reconnecting, reporting dropped frames, sending a malformed message.

The mock shares no code with the backend. It is checked by the L2 suite: a mock that fails
conformance is a failed build, so the backend is never developed against a wrong stand-in.

### 2.2 Gateway core host tests

The provisioning cases that depend on ordering and loss between a leaf and a hub are tested here,
against the real gate code:

- A foreign device asks first, then the named device.
- The named device asks while a rejection is being processed.
- The confirmation fails verification.
- The named device never asks; the session times out.
- The broker link drops while inclusion is open.
- The operator cancels at each step of the handshake.

The fake `IDevice` reproduces what the library does at its interface: which callbacks fire, in
what order, with a null packet on error. Its behavior is taken from the library's code and
corrected from board logs when risk check R1 is run.

### 2.3 Scenario files and sim to real

A scenario is a short file of steps and expectations, for example: register device A; power on A
and B; open inclusion for A; expect `rejected` for B; expect A **joined**; expect A **ok** within
its interval.

- Against the mock hub the runner performs every step itself.
- Against boards the runner performs the console steps and prompts for the physical ones ("power
  on node B now"), waits for the maintainer to confirm, then checks the same expectations.
- A scenario that passes on the mock and fails on boards means the mock is wrong. The mock is
  corrected, and the fake `IDevice` too if the difference is in the library's behavior.

### 2.4 Hardware checklist

For what no scenario can express (the setup access point, the display, the button, a power cycle),
a written checklist: one numbered step per line, each with the expected result and a pass/fail
box. The maintainer does the physical steps and confirms each one; results are read from the
console and from captured serial logs.

Bench set: one hub and two nodes at minimum; a third node acting as relay for the multi-hop step.
The full run is done once with a Heltec V3 hub and once with a XIAO ESP32S3 hub.

No board is erased or flashed without the maintainer's explicit go-ahead for that board.

## 3. Environments

| Environment | Used for |
|---|---|
| Developer machine | L1–L4, build gate. No hardware, no network beyond localhost. |
| Bench, local network without internet | L2 on real hubs, L5. Internet is disconnected for the run to prove NFR-01. |
| Raspberry Pi (arm64) | One L5 run with the backend on the Pi, to prove NFR-02. |

## 4. Traceability

Every requirement, the level that verifies it, and the test. Test identifiers are stable names used
in the code and in the checklist. Prefixes: `UT` backend unit, `GT` gateway core host test, `CT`
contract conformance, `IT` system scenario, `E2E` browser, `HW` on boards.

### 4.1 Functional

| Requirement | Level | Test |
|---|---|---|
| REQ-01 Setup mode | L5 | `HW-01` fresh hub shows access point within 10 s; display shows its name. |
| REQ-02 Setup page | L5 | `HW-02` network list shown, save leaves setup mode; `HW-03` wrong password returns to setup within 60 s. |
| REQ-03 Reconnection | L1, L2, L5 | `GT-STATE-*` every transition of the gateway state machine; `CT-RECONNECT` status first after reconnect; `HW-04` power cycle; `HW-05` WiFi off and on; `HW-06` backend stopped and started. |
| REQ-04 Return to setup | L5 | `HW-07` 3 s press; `HW-08` keys and inclusion state intact afterwards; `HW-09` factory reset. |
| REQ-05 Finding the backend | L3, L5 | `IT-DISCOVERY` service is advertised; `HW-10` hub connects with no address; `HW-11` entered address wins. |
| REQ-06 Hub status | L2, L3, L4, L5 | `CT-STATUS` fields and retention; `CT-LASTWILL` offline on abrupt disconnect; `IT-HUB-LIST`; `E2E-HUBS`; `HW-12` offline within 30 s of power loss. |
| REQ-07 Hub naming | L3, L4 | `IT-HUB-RENAME`; `E2E-HUB-RENAME`. |
| REQ-08 Chip-derived IDs | L5 | `HW-13` one image, two boards, two IDs; `HW-14` ID stable across reflash. |
| REQ-09 Registering | L1, L3, L4 | `UT-ID-VALID`; `IT-REGISTER`, `IT-REGISTER-DUP`; `E2E-REGISTER`. |
| REQ-10 Including | L1, L2, L3, L4, L5 | `GT-GATE-SUCCESS`; `CT-INCL-ORDER` event order; `IT-INCLUDE`; `E2E-INCLUDE` steps appear live; `HW-15` real device reaches joined. |
| REQ-11 Only the named device | L1, L2, L3, L5 | `GT-GATE-FOREIGN-FIRST`, `GT-GATE-FOREIGN-DURING`; `CT-INCL-REJECT`; `IT-INCLUDE-REJECT`; `HW-16` two nodes, one joins; `HW-17` the other reports not included and sends nothing. |
| REQ-12 Inclusion ends | L1, L2, L3 | `GT-GATE-VERIFY-FAIL`, `GT-GATE-TIMEOUT`, `GT-GATE-CANCEL`, `GT-GATE-LINK-DROP`; `CT-INCL-CANCEL`, `CT-INCL-TIMEOUT`, `CT-INCL-FAIL`, `CT-INCL-BUSY`, `CT-INCL-DISCONNECT`; `IT-INCLUSION-CLOSE`. |
| REQ-13 Editing | L3, L4 | `IT-DEVICE-EDIT`, `IT-DEVICE-REMOVE` (reappears as unknown); `E2E-DEVICE-EDIT`. |
| REQ-14 Device states | L1, L3, L4 | `UT-STATE-*` one per rule and transition; `IT-STATE-QUIET` with a mock device going silent; `E2E-STATES`. |
| REQ-15 Link data | L1, L3, L4, L5 | `UT-LOSS-GAP`, `UT-LOSS-RESTART`; `IT-LINK-DATA`; `E2E-RELAY-NOTE`; `HW-18` relayed node shows hops and last hop. |
| REQ-16 Live updates | L3, L4, L5 | `IT-WS-LATENCY` frame to event under 2 s; `E2E-LIVE`; `HW-19`. |
| REQ-17 Recent frames | L3, L4 | `IT-FRAMES-100`; `E2E-FRAMES`. |
| REQ-18 Unknown devices | L3, L4, L5 | `IT-UNKNOWN`, `IT-ADOPT` (earlier frames kept); `E2E-ADOPT`; `HW-20` a node included before the console existed. |
| REQ-19 Open stream | L2, L3, L5 | `CT-RX` frame fields as in the contract; `IT-EXTERNAL-SUB` a second client sees every frame; `HW-21` stock MQTT client on the bench. |
| REQ-20 Persistence | L3 | `IT-RESTART` everything present after a backend restart. |
| REQ-21 Several hubs | L3, L4 | `IT-TWO-HUBS`; `E2E-TWO-HUBS`. |

### 4.2 Non-functional

| Requirement | Level | Test |
|---|---|---|
| NFR-01 No internet | L5 | The whole L5 run is done with internet disconnected. |
| NFR-02 One program | Build, L5 | `BUILD-CROSS` builds for macOS and Linux, x86-64 and arm64; `HW-22` L5 subset with the backend on a Raspberry Pi. |
| NFR-03 Library untouched | Build | `BUILD-SRC-DIFF` fails if the change touches `src/`; existing library builds and examples still pass. |
| NFR-04 Supported hubs | Build, L5 | `BUILD-FW` zero warnings, both boards; L5 run on both. |
| NFR-05 Versioned contract | L2 | `CT-STATUS` checks `contract`; `CT-TOPIC-PREFIX`. |
| NFR-06 Mesh comes first | L1, L2, L5 | `GT-QUEUE-FULL`, `GT-QUEUE-OFFLINE`; `CT-DROPPED` counter reported after reconnect; `HW-23` node-to-node traffic continues with the backend stopped. |
| NFR-07 Capacity | L3 | `IT-LOAD` 2 hubs × 20 devices, one frame per 10 s each, 1 hour, zero frames missing in the store, `IT-WS-LATENCY` still holds. Run before release, not on every change. |
| NFR-08 Bounded storage | L3 | `IT-RETENTION` no device exceeds 5,000 stored frames. |

Security position S1–S3 is not tested; it is a stated limit. `HW-17` demonstrates S3's honest-device
case only.

## 5. Risk checks

The technical design lists six assumptions (R1–R6). All are checked on real boards in the real
track: R2–R6 when the Arduino shell is started, R1 before real provisioning. Each check is a short
throwaway program with a written result.

| Risk | Check | Passed when |
|---|---|---|
| R1 | Hub closes inclusion on a foreign request. | In 10 attempts the foreign node never becomes included; the named node joins afterwards each time. |
| R2 | Run-time WiFi settings. | A hub built with no WiFi settings joins a network given at run time. |
| R3 | Setup page and restart. | Page served through the portal; hub restarts into client mode 10 times out of 10. |
| R4 | Fit. | Both boards build and run mesh + WiFi + MQTT for 1 hour with stable free memory. |
| R5 | Storage. | Longest-allowed settings stored and read back with keys and inclusion state intact. |
| R6 | XIAO display and button. | Display shows text; long press is detected. |

## 6. Pass criteria

- **Per change:** L1–L4 and the build gates pass.
- **Per mock-track milestone:** the above.
- **Per real-track milestone:** the above, plus the L2 run on a real hub and the L5 scenarios and
  checklist steps the milestone's exit criteria name.
- **Release of this version:** every test in §4 passes; the full L5 checklist passes on both hub
  boards with internet disconnected; `IT-LOAD` passes.

## 7. When a test fails

- A failing automated test blocks the change.
- A failing hardware step is recorded with the serial log and the console's view at that moment.
  It is fixed and the step rerun, or the requirement is changed with the maintainer's agreement
  and an entry in the decision log. A failed step is never waived silently.
- If hardware shows the design is wrong, the design document is changed first, then the code.
