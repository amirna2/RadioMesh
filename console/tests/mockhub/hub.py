"""The mock hub: an MQTT client that behaves as the hub contract says a hub must."""

import json
import threading
import time

import paho.mqtt.client as mqtt

from .device import MockDevice

PREFIX = "radiomesh/v1"
KEEPALIVE_S = 15
STATUS_PERIOD_S = 60
LAST_WILL = '{"online":false}'


class MockHub:
    def __init__(
        self,
        hub_id: str,
        host: str,
        port: int,
        name: str = "MockHub",
        fw: str = "mock-0.1.0",
        devices: list[MockDevice] | tuple[MockDevice, ...] = (),
    ):
        self.hub_id = hub_id
        self.host = host
        self.port = port
        self.name = name
        self.fw = fw
        self._lock = threading.Lock()
        self._devices: dict[str, MockDevice] = {}
        self._due: dict[str, float] = {}
        self._initial_devices = list(devices)
        self._client: mqtt.Client | None = None
        self._connected = threading.Event()
        self._stop = threading.Event()
        self._timer: threading.Thread | None = None
        self._started_at = 0.0
        self._next_status = 0.0

    def topic(self, leaf: str) -> str:
        return f"{PREFIX}/{self.hub_id}/{leaf}"

    @property
    def running(self) -> bool:
        return self._client is not None

    def start(self) -> None:
        """Connect with the last-will, publish status and start the devices."""
        if self.running:
            raise RuntimeError("mock hub is already running")
        client = mqtt.Client(
            mqtt.CallbackAPIVersion.VERSION2,
            client_id=f"rm-hub-{self.hub_id}",
            protocol=mqtt.MQTTv311,
            clean_session=True,
        )
        client.will_set(self.topic("status"), LAST_WILL, qos=1, retain=True)
        client.on_connect = self._on_connect
        self._connected.clear()
        self._stop.clear()
        self._started_at = time.monotonic()
        # Set before connecting: the connect callback builds the status from it.
        self._client = client
        try:
            client.connect(self.host, self.port, keepalive=KEEPALIVE_S)
        except OSError:
            self._client = None
            raise
        client.loop_start()
        if not self._connected.wait(10):
            self._abandon()
            raise RuntimeError(f"mock hub could not connect to {self.host}:{self.port}")
        for device in self._initial_devices:
            self.add_device(device)
        self._timer = threading.Thread(target=self._run, name=f"mockhub-{self.hub_id}", daemon=True)
        self._timer.start()

    def stop(self) -> None:
        """Disconnect cleanly. The broker does not publish the last-will."""
        client = self._halt()
        if client is not None:
            client.disconnect()
            client.loop_stop()

    def kill(self) -> None:
        """Drop the TCP connection without DISCONNECT, as a power cut would."""
        client = self._halt()
        if client is not None:
            client.loop_stop()  # first, so the client does not reconnect by itself
            sock = client.socket()
            if sock is not None:
                sock.close()

    def add_device(self, device: MockDevice) -> None:
        """Power a device on. Its first frame follows one interval later."""
        with self._lock:
            self._devices[device.device_id] = device
            self._due[device.device_id] = time.monotonic() + device.interval_s

    def remove_device(self, device_id: str) -> None:
        """Power a device off."""
        with self._lock:
            self._devices.pop(device_id, None)
            self._due.pop(device_id, None)

    def send_frame(self, device_id: str) -> dict:
        """Publish one rx message for the device now and return its payload."""
        with self._lock:
            frame = self._devices[device_id].next_frame(self.hub_id)
        self._publish("rx", json.dumps(frame, separators=(",", ":")).encode())
        return frame

    def publish_raw(self, subtopic: str, payload: bytes) -> None:
        """Publish arbitrary bytes on one of the hub's topics, for malformed-message tests."""
        self._publish(subtopic, payload)

    def status(self) -> dict:
        """The hub's current status message (contract section 4)."""
        client = self._client
        sock = client.socket() if client is not None else None
        return {
            "online": True,
            "contract": 1,
            "name": self.name,
            "fw": self.fw,
            "ip": sock.getsockname()[0] if sock is not None else "0.0.0.0",
            "wifiRssi": -55,
            "up": int(time.monotonic() - self._started_at),
            "inclusion": "",
            "dropped": 0,
        }

    def _on_connect(self, client, _userdata, _flags, reason_code, _properties) -> None:
        if reason_code.is_failure:
            return
        # Contract section 9: status is the first thing published on a connection.
        self._publish_status(client)
        self._connected.set()

    def _publish_status(self, client: mqtt.Client) -> None:
        payload = json.dumps(self.status(), separators=(",", ":"))
        client.publish(self.topic("status"), payload, qos=1, retain=True)
        self._next_status = time.monotonic() + STATUS_PERIOD_S

    def _publish(self, leaf: str, payload: bytes) -> None:
        client = self._client
        if client is None:
            raise RuntimeError("mock hub is not running")
        client.publish(self.topic(leaf), payload, qos=0)

    def _run(self) -> None:
        while not self._stop.wait(0.02):
            now = time.monotonic()
            with self._lock:
                due = [d for d in self._devices.values() if self._due[d.device_id] <= now]
                for device in due:
                    self._due[device.device_id] = now + device.interval_s
            for device in due:
                try:
                    self.send_frame(device.device_id)
                except (KeyError, RuntimeError):
                    pass  # powered off, or the hub stopped, since the check above
            client = self._client
            if client is not None and now >= self._next_status:
                self._publish_status(client)

    def _halt(self) -> mqtt.Client | None:
        """Stop the device timer and hand back the client for the caller to close."""
        self._stop.set()
        if self._timer is not None:
            self._timer.join()
            self._timer = None
        client, self._client = self._client, None
        with self._lock:
            self._devices.clear()
            self._due.clear()
        return client

    def _abandon(self) -> None:
        client = self._halt()
        if client is not None:
            client.loop_stop()
