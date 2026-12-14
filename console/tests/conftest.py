"""Fixtures shared by the conformance, system, browser and scenario tests."""

import json
import os
import signal
import socket
import subprocess
import tempfile
import threading
import time
from dataclasses import dataclass
from pathlib import Path

import paho.mqtt.client as mqtt
import pytest

from mockhub import MockDevice, MockHub

CONSOLE_DIR = Path(__file__).resolve().parent.parent
RMCONSOLE = CONSOLE_DIR / "bin" / "rmconsole"
MOCK_HUB_ID = "A1B2C3D4"


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def wait_until(predicate, timeout: float, what: str, interval: float = 0.05):
    """Poll predicate until it returns something truthy; fail the test after timeout."""
    deadline = time.monotonic() + timeout
    while True:
        value = predicate()
        if value:
            return value
        if time.monotonic() >= deadline:
            raise AssertionError(f"timed out after {timeout:g} s waiting for {what}")
        time.sleep(interval)


class Backend:
    """A running rmconsole process on free local ports with its own data directory."""

    def __init__(self, data_dir: str):
        self.data_dir = data_dir
        self.http_port = free_port()
        self.mqtt_host = "127.0.0.1"
        self.mqtt_port = free_port()
        self.http_url = f"http://127.0.0.1:{self.http_port}"
        self.ws_url = f"ws://127.0.0.1:{self.http_port}/api/v1/events"
        self.log: list[str] = []
        self._proc: subprocess.Popen | None = None

    def start(self) -> None:
        if not RMCONSOLE.exists():
            pytest.exit(f"{RMCONSOLE} is missing. Build it first: make -C console build", 2)
        ready = threading.Event()
        proc = subprocess.Popen(
            [
                str(RMCONSOLE),
                "--http", f"127.0.0.1:{self.http_port}",
                "--mqtt", f"127.0.0.1:{self.mqtt_port}",
                "--data", self.data_dir,
            ],
            stderr=subprocess.PIPE,
            text=True,
        )

        def drain() -> None:
            for line in proc.stderr:
                self.log.append(line.rstrip())
                if "rmconsole: http=" in line:
                    ready.set()
            ready.set()  # the process ended; stop waiting

        self._drain = threading.Thread(target=drain, daemon=True)
        self._drain.start()
        self._proc = proc
        if not ready.wait(10) or proc.poll() is not None:
            self.stop()
            raise RuntimeError("rmconsole did not start:\n" + "\n".join(self.log))

    def stop(self) -> None:
        proc, self._proc = self._proc, None
        if proc is None:
            return
        if proc.poll() is None:
            proc.send_signal(signal.SIGINT)
            try:
                proc.wait(10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        self._drain.join(5)
        proc.stderr.close()

    def restart(self) -> None:
        """Stop and start again on the same ports and the same data directory."""
        self.stop()
        self.start()


@pytest.fixture
def backend():
    with tempfile.TemporaryDirectory(prefix="rmconsole-test-") as data_dir:
        b = Backend(data_dir)
        b.start()
        try:
            yield b
        finally:
            b.stop()


@dataclass
class Message:
    topic: str
    payload: bytes
    retained: bool

    def json(self):
        return json.loads(self.payload)


class Observer:
    """A stock MQTT client subscribed to radiomesh/# that records what it receives."""

    def __init__(self, host: str, port: int):
        self.messages: list[Message] = []
        self._lock = threading.Lock()
        self._subscribed = threading.Event()
        self._client = mqtt.Client(mqtt.CallbackAPIVersion.VERSION2, protocol=mqtt.MQTTv311)
        self._client.on_connect = lambda c, *_: c.subscribe("radiomesh/#", qos=1)
        self._client.on_subscribe = lambda *_: self._subscribed.set()
        self._client.on_message = self._on_message
        self._client.connect(host, port, keepalive=30)
        self._client.loop_start()
        if not self._subscribed.wait(10):
            self.close()
            raise RuntimeError(f"observer could not subscribe on {host}:{port}")

    def _on_message(self, _client, _userdata, msg) -> None:
        with self._lock:
            self.messages.append(Message(msg.topic, bytes(msg.payload), bool(msg.retain)))

    def snapshot(self) -> list[Message]:
        with self._lock:
            return list(self.messages)

    def wait_for(self, predicate, timeout: float, what: str = "a matching message") -> Message:
        """Return the first recorded message for which predicate is true."""

        def find():
            return next((m for m in self.snapshot() if predicate(m)), None)

        return wait_until(find, timeout, what)

    def close(self) -> None:
        self._client.disconnect()
        self._client.loop_stop()


@dataclass
class HubUnderTest:
    hub_id: str
    mock: MockHub | None  # None when the tests run against a real hub

    @property
    def is_real(self) -> bool:
        return self.mock is None

    def topic(self, leaf: str) -> str:
        return f"radiomesh/v1/{self.hub_id}/{leaf}"


@pytest.fixture
def broker_addr(request) -> tuple[str, int]:
    """The broker the hub under test is connected to.

    For a real hub (RM_HUB_ID set) that is an already running console, given by
    RM_MQTT_HOST and RM_MQTT_PORT. Otherwise it is the test's own backend.
    """
    if os.environ.get("RM_HUB_ID"):
        return (
            os.environ.get("RM_MQTT_HOST", "127.0.0.1"),
            int(os.environ.get("RM_MQTT_PORT", "1883")),
        )
    b = request.getfixturevalue("backend")
    return b.mqtt_host, b.mqtt_port


@pytest.fixture
def make_observer(broker_addr):
    observers: list[Observer] = []

    def make() -> Observer:
        o = Observer(*broker_addr)
        observers.append(o)
        return o

    yield make
    for o in observers:
        o.close()


@pytest.fixture
def hub_under_test(broker_addr):
    """The hub the conformance tests check: a mock, or a real one named by RM_HUB_ID."""
    real_id = os.environ.get("RM_HUB_ID")
    if real_id:
        yield HubUnderTest(real_id, None)
        return
    mock = MockHub(
        MOCK_HUB_ID,
        *broker_addr,
        devices=[MockDevice("0000AB01", interval_s=1.0), MockDevice("0000AB02", interval_s=1.5)],
    )
    mock.start()
    try:
        yield HubUnderTest(MOCK_HUB_ID, mock)
    finally:
        if mock.running:
            mock.stop()


@pytest.fixture
def observer(hub_under_test, make_observer) -> Observer:
    """An observer that subscribed after the hub under test came up."""
    return make_observer()


@pytest.fixture
def mock_hub(backend):
    """A started mock hub with one device that sends only when told to."""
    hub = MockHub(
        MOCK_HUB_ID,
        backend.mqtt_host,
        backend.mqtt_port,
        devices=[MockDevice("0000AB01", interval_s=3600)],
    )
    hub.start()
    try:
        yield hub
    finally:
        if hub.running:
            hub.stop()
