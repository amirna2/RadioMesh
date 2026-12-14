"""Runs a scenario file against the console.

A scenario is a list of steps. `power_on` and `power_off` act on the hub and its devices;
every `expect_*` step checks through the console's HTTP API and WebSocket only. With the
target "mock" the hub and devices are a MockHub; with "real" the runner asks the operator
to switch the real ones and waits. The same file runs on both.

    uv run python -m scenarios.runner scenarios/m1_frames_live.yaml --target mock
"""

import argparse
import re
import sys
import time
from pathlib import Path
from types import SimpleNamespace

import yaml

from consoleclient import EventStream, find_hub
from mockhub import MockDevice, MockHub

DEVICE_ID = re.compile(r"[0-9A-F]{8}")
TARGETS = ("mock", "real")


class ScenarioError(Exception):
    """A scenario file is invalid, or one of its expectations was not met."""


def run_scenario(path, backend, target: str = "mock") -> None:
    """Run the scenario at `path`. Raises ScenarioError naming the step that failed.

    `backend` needs `http_url`, and for the mock target `mqtt_host` and `mqtt_port`.
    """
    if target not in TARGETS:
        raise ScenarioError(f"unknown target {target!r}; use one of {', '.join(TARGETS)}")
    scenario = _load(Path(path))
    run = _Run(scenario, backend, target)
    try:
        for number, step in enumerate(scenario["steps"], start=1):
            try:
                run.step(step)
            except ScenarioError as error:
                raise ScenarioError(f"{scenario['name']}: step {number} {step}: {error}") from None
    finally:
        run.close()


def _load(path: Path) -> dict:
    try:
        scenario = yaml.safe_load(path.read_text())
    except yaml.YAMLError as error:
        raise ScenarioError(f"{path}: not valid YAML: {error}") from None
    if not isinstance(scenario, dict):
        raise ScenarioError(f"{path}: a scenario is a mapping with name, hub and steps")
    scenario.setdefault("name", path.stem)
    scenario.setdefault("devices", [])
    hub = scenario.get("hub")
    if not isinstance(hub, dict):
        raise ScenarioError(f"{path}: 'hub' with an 'id' is required")
    _check_id(path, "hub id", hub.get("id"))
    for device in scenario["devices"]:
        if not isinstance(device, dict):
            raise ScenarioError(f"{path}: each device is a mapping with an 'id'")
        _check_id(path, "device id", device.get("id"))
    steps = scenario.get("steps")
    if not isinstance(steps, list) or not steps:
        raise ScenarioError(f"{path}: 'steps' must be a non-empty list")
    for number, step in enumerate(steps, start=1):
        if not isinstance(step, dict) or len(step) != 1:
            raise ScenarioError(f"{path}: step {number} must be a single 'kind: value' entry")
    return scenario


def _check_id(path: Path, what: str, value) -> None:
    if not isinstance(value, str) or not DEVICE_ID.fullmatch(value):
        raise ScenarioError(
            f"{path}: {what} {value!r} must be 8 uppercase hex digits in quotes, e.g. \"0000AB01\""
        )


class _Run:
    def __init__(self, scenario: dict, backend, target: str):
        self.backend = backend
        self.target = target
        self.hub_id: str = scenario["hub"]["id"]
        self.devices: dict[str, dict] = {d["id"]: d for d in scenario["devices"]}
        self.mock: MockHub | None = None
        self.stream = EventStream(backend)

    def close(self) -> None:
        self.stream.close()
        if self.mock is not None and self.mock.running:
            self.mock.stop()

    def step(self, step: dict) -> None:
        (kind, value), = step.items()
        handler = getattr(self, f"_{kind}", None)
        if handler is None:
            raise ScenarioError(f"unknown step kind {kind!r}")
        handler(value)

    # Actions.

    def _power_on(self, what) -> None:
        if self.target == "real":
            self._ask(f"Power on {self._describe(what)} now")
        elif what == "hub":
            self.mock = MockHub(self.hub_id, self.backend.mqtt_host, self.backend.mqtt_port)
            self.mock.start()
        else:
            device = self._device(what)
            self._running_mock().add_device(
                MockDevice(device["id"], interval_s=float(device.get("interval_s", 10)))
            )

    def _power_off(self, what) -> None:
        if self.target == "real":
            self._ask(f"Power off {self._describe(what)} now")
        elif what == "hub":
            self._running_mock().kill()  # a power cut, not a clean disconnect
        else:
            self._running_mock().remove_device(self._device(what)["id"])

    # Expectations: through the console's API only.

    def _expect_hub(self, want) -> None:
        online, within = self._args(want, "online", "within_s")
        seen: list = [None]

        def matches() -> bool:
            seen[0] = find_hub(self.backend, self.hub_id)
            return seen[0] is not None and seen[0]["online"] == online

        if not self._wait(matches, within):
            state = "not listed" if seen[0] is None else (
                "online" if seen[0]["online"] else "offline")
            raise ScenarioError(
                f"expected hub {self.hub_id} to be {'online' if online else 'offline'} "
                f"within {within} s, but it is {state}"
            )

    def _expect_frames(self, want) -> None:
        device, at_least, within = self._args(want, "device", "at_least", "within_s")
        device = self._device(device)["id"]

        def count() -> int:
            return sum(1 for f in self.stream.frames()
                       if f["hub"] == self.hub_id and f["src"] == device)

        if not self._wait(lambda: count() >= at_least, within):
            raise ScenarioError(
                f"expected at least {at_least} frame(s) from {device} within {within} s, "
                f"got {count()}"
            )

    # Helpers.

    def _args(self, value, *names):
        if not isinstance(value, dict) or any(name not in value for name in names):
            raise ScenarioError(f"needs {', '.join(names)}")
        return tuple(value[name] for name in names)

    def _device(self, device_id) -> dict:
        if device_id not in self.devices:
            raise ScenarioError(f"device {device_id!r} is not listed under 'devices'")
        return self.devices[device_id]

    def _describe(self, what) -> str:
        return f"hub {self.hub_id}" if what == "hub" else f"device {self._device(what)['id']}"

    def _running_mock(self) -> MockHub:
        if self.mock is None or not self.mock.running:
            raise ScenarioError("the hub is not powered on")
        return self.mock

    def _ask(self, instruction: str) -> None:
        print(f">>> {instruction}, then press Enter", flush=True)
        input()

    @staticmethod
    def _wait(predicate, within_s: float) -> bool:
        deadline = time.monotonic() + within_s
        while not predicate():
            if time.monotonic() >= deadline:
                return False
            time.sleep(0.05)
        return True


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="scenarios.runner", description=__doc__.split("\n")[0])
    parser.add_argument("file", help="scenario file")
    parser.add_argument("--target", choices=TARGETS, default="mock")
    parser.add_argument("--http", default="http://127.0.0.1:8080", help="console URL")
    parser.add_argument("--mqtt", default="127.0.0.1:1883",
                        help="console broker as host:port (mock target only)")
    args = parser.parse_args(argv)

    host, _, port = args.mqtt.rpartition(":")
    if not host or not port.isdigit():
        parser.error("--mqtt must be host:port")
    backend = SimpleNamespace(http_url=args.http.rstrip("/"), mqtt_host=host, mqtt_port=int(port))
    try:
        run_scenario(args.file, backend, args.target)
    except ScenarioError as error:
        print(f"FAILED  {error}")
        return 1
    except OSError as error:
        print(f"FAILED  could not reach the console at {args.http}: {error}")
        return 1
    print(f"PASSED  {args.file}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
