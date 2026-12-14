"""A small client for the console's HTTP API and WebSocket.

`backend` is anything with an `http_url` attribute, such as the test fixture.
"""

import json
import threading

import requests
from websockets.sync.client import connect


def get_hubs(backend) -> list[dict]:
    resp = requests.get(f"{backend.http_url}/api/v1/hubs", timeout=5)
    resp.raise_for_status()
    return resp.json()


def find_hub(backend, hub_id: str) -> dict | None:
    return next((h for h in get_hubs(backend) if h["id"] == hub_id), None)


class EventStream:
    """The console's live events, collected from the WebSocket in the background."""

    def __init__(self, backend):
        self.events: list[dict] = []
        self._lock = threading.Lock()
        ws_url = "ws" + backend.http_url.removeprefix("http") + "/api/v1/events"
        self._connection = connect(ws_url, open_timeout=5)
        self._ws = self._connection.__enter__()
        self._thread = threading.Thread(target=self._read, daemon=True)
        self._thread.start()

    def _read(self) -> None:
        try:
            for message in self._ws:
                with self._lock:
                    self.events.append(json.loads(message))
        except Exception:  # noqa: BLE001 - the connection closing ends the stream
            pass

    def snapshot(self) -> list[dict]:
        with self._lock:
            return list(self.events)

    def frames(self) -> list[dict]:
        return [e["frame"] for e in self.snapshot() if e["type"] == "frame"]

    def close(self) -> None:
        self._connection.__exit__(None, None, None)
        self._thread.join(5)

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.close()
