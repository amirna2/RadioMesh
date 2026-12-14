"""IT-HUB-LIST and IT-WS-LATENCY: hubs and live frames through the console API."""

import time

from consoleclient import EventStream, find_hub, get_hubs
from conftest import MOCK_HUB_ID, wait_until


def test_no_hubs_at_first(backend):
    assert get_hubs(backend) == []


def test_hub_appears(backend, mock_hub):
    """REQ-06 AC1: a hub that connects is listed online with what it reported."""
    hub = wait_until(
        lambda: (h := find_hub(backend, MOCK_HUB_ID)) and h["online"] and h,
        5, "the mock hub to be listed online",
    )
    assert hub["name"] == mock_hub.name
    assert hub["fw"] == mock_hub.fw
    assert hub["ip"] == mock_hub.status()["ip"]
    assert hub["contract"] == 1


def test_hub_goes_offline(backend, mock_hub):
    """REQ-06 AC2: a hub that vanishes is shown offline within 30 s, and stays listed."""
    wait_until(lambda: (h := find_hub(backend, MOCK_HUB_ID)) and h["online"], 5,
               "the mock hub to be listed online")
    with EventStream(backend) as stream:
        mock_hub.kill()
        hub = wait_until(
            lambda: (h := find_hub(backend, MOCK_HUB_ID)) and not h["online"] and h,
            30, "the mock hub to be listed offline",
        )
        assert hub["name"] == mock_hub.name, "the hub lost its name when it went offline"
        wait_until(
            lambda: any(e["type"] == "hub" and e["hub"]["id"] == MOCK_HUB_ID
                        and not e["hub"]["online"] for e in stream.snapshot()),
            2, "a live hub event saying the hub is offline",
        )


def test_frame_event_under_2s(backend, mock_hub):
    """REQ-16: a frame reaches a connected browser in under 2 s."""
    wait_until(lambda: find_hub(backend, MOCK_HUB_ID), 5, "the mock hub to be listed")
    with EventStream(backend) as stream:
        sent = mock_hub.send_frame("0000AB01")
        start = time.monotonic()
        frame = wait_until(
            lambda: next((f for f in stream.frames()
                          if f["src"] == sent["src"] and f["fc"] == sent["fc"]), None),
            2, "the frame event", interval=0.005,
        )
        elapsed = time.monotonic() - start

    assert elapsed < 2
    assert frame["hub"] == MOCK_HUB_ID
    for field, value in sent.items():
        assert frame[field] == value, f"{field} changed on the way through the console"
    assert frame["receivedAt"]
