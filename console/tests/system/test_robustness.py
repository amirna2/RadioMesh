"""Conditions the named tests do not cover (milestone 1 plan, Review Focus 1, 2 and 4)."""

import json

import paho.mqtt.client as mqtt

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


def publish_and_wait(backend, topic: str, payload: str) -> None:
    """Publish as a separate client at QoS 1 and return once the broker has acknowledged."""
    client = mqtt.Client(mqtt.CallbackAPIVersion.VERSION2, protocol=mqtt.MQTTv311)
    client.connect(backend.mqtt_host, backend.mqtt_port)
    client.loop_start()
    try:
        client.publish(topic, payload, qos=1).wait_for_publish(5)
    finally:
        client.disconnect()
        client.loop_stop()


def test_foreign_topics_ignored(backend, mock_hub):
    """Messages outside the contract topics create no hubs and no frames."""
    wait_until(lambda: find_hub(backend, MOCK_HUB_ID), 5, "the mock hub to be listed")

    with EventStream(backend) as stream:
        first = mock_hub.send_frame("0000AB01")
        wait_until(lambda: any(f["fc"] == first["fc"] for f in stream.frames()), 2,
                   "the first frame's event")

        for topic in ("radiomesh/v2/FFFFFFFF/rx", "radiomesh/v1/ffffffff/rx", "elsewhere/rx"):
            publish_and_wait(backend, topic, json.dumps(first))

        # The broker has handled the foreign messages; a frame sent now comes after them.
        marker = mock_hub.send_frame("0000AB01")
        wait_until(lambda: any(f["fc"] == marker["fc"] for f in stream.frames()), 2,
                   "the marker frame's event")
        assert [f["fc"] for f in stream.frames()] == [first["fc"], marker["fc"]], (
            "a message on a foreign topic produced a frame event"
        )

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
