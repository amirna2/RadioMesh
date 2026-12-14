"""IT-EXTERNAL-SUB: the frame stream is open to any MQTT client (REQ-19)."""

from consoleclient import EventStream, find_hub
from conftest import MOCK_HUB_ID, wait_until


def test_stock_client_sees_frames(backend, mock_hub, make_observer):
    wait_until(lambda: find_hub(backend, MOCK_HUB_ID), 5, "the mock hub to be listed")
    observer = make_observer()
    rx_topic = mock_hub.topic("rx")

    with EventStream(backend) as stream:
        sent = [mock_hub.send_frame("0000AB01") for _ in range(20)]
        sent_fcs = [f["fc"] for f in sent]

        def observed():
            return [m.json()["fc"] for m in observer.snapshot() if m.topic == rx_topic]

        wait_until(lambda: len(observed()) >= 20, 5, "20 frames at the stock MQTT client")
        wait_until(lambda: len(stream.frames()) >= 20, 5, "20 frame events on the WebSocket")

        assert observed() == sent_fcs
        assert [f["fc"] for f in stream.frames()] == sent_fcs
