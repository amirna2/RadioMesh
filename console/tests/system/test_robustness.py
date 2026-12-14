"""Conditions the named tests do not cover (milestone 1 plan, Review Focus 1, 2 and 4)."""

import json

import paho.mqtt.publish as publish

from consoleclient import EventStream, find_hub, get_hubs
from conftest import MOCK_HUB_ID, wait_until


def test_malformed_ignored(backend, mock_hub):
    """A hub that sends rubbish does not stop the console."""
    wait_until(lambda: find_hub(backend, MOCK_HUB_ID), 5, "the mock hub to be listed")
    with EventStream(backend) as stream:
        mock_hub.publish_raw("rx", b"not json")
        mock_hub.publish_raw("rx", b'{"src":"0000AB01"}')
        mock_hub.publish_raw("status", b"\xff\xfe")
        sent = mock_hub.send_frame("0000AB01")

        wait_until(lambda: any(f["fc"] == sent["fc"] for f in stream.frames()), 2,
                   "the valid frame's event")
        assert len(stream.frames()) == 1, "a malformed message produced a frame event"

    hub = find_hub(backend, MOCK_HUB_ID)
    assert hub is not None and hub["online"], "a malformed status changed the hub"


def test_foreign_topics_ignored(backend, mock_hub):
    """Messages outside the contract topics create no hubs and no frames."""
    wait_until(lambda: find_hub(backend, MOCK_HUB_ID), 5, "the mock hub to be listed")
    foreign = json.dumps(mock_hub.send_frame("0000AB01"))

    with EventStream(backend) as stream:
        for topic in ("radiomesh/v2/FFFFFFFF/rx", "radiomesh/v1/ffffffff/rx", "elsewhere/rx"):
            publish.single(topic, foreign, hostname=backend.mqtt_host, port=backend.mqtt_port)
        marker = mock_hub.send_frame("0000AB01")
        wait_until(lambda: any(f["fc"] == marker["fc"] for f in stream.frames()), 2,
                   "the marker frame's event")
        assert len(stream.frames()) == 1, "a message on a foreign topic produced a frame event"

    assert [h["id"] for h in get_hubs(backend)] == [MOCK_HUB_ID]


def test_restart_lists_hubs_offline(backend, mock_hub):
    """After a console restart a stored hub is listed, and offline until it reconnects."""
    wait_until(lambda: (h := find_hub(backend, MOCK_HUB_ID)) and h["online"], 5,
               "the mock hub to be listed online")
    mock_hub.send_frame("0000AB01")
    mock_hub.stop()

    backend.restart()

    hub = find_hub(backend, MOCK_HUB_ID)
    assert hub is not None, "the hub was forgotten across the restart"
    assert not hub["online"]
    assert hub["name"] == mock_hub.name

    mock_hub.start()
    wait_until(lambda: find_hub(backend, MOCK_HUB_ID)["online"], 5,
               "the hub to be online again after it reconnected")
