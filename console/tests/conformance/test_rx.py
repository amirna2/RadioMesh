"""CT-RX: the hub's rx message (hub contract section 5)."""

import re

DEVICE_ID = re.compile(r"[0-9A-F]{8}")
HEX_BYTES = re.compile(r"([0-9A-F]{2})*")
INT_FIELDS = ("topic", "devType", "hops", "fc", "rssi", "len")


def is_int(value) -> bool:
    return isinstance(value, int) and not isinstance(value, bool)


def test_rx_fields(hub_under_test, observer):
    topic = hub_under_test.topic("rx")
    msg = observer.wait_for(lambda m: m.topic == topic, 30, f"a message on {topic}")
    rx = msg.json()

    assert isinstance(rx, dict)
    assert not msg.retained, "rx must not be retained"
    for field in ("src", "dst", "lastHop"):
        assert isinstance(rx.get(field), str) and DEVICE_ID.fullmatch(rx[field]), (
            f"{field!r} is {rx.get(field)!r}, want 8 uppercase hex digits"
        )
    for field in INT_FIELDS:
        assert is_int(rx.get(field)), f"{field!r} is {rx.get(field)!r}, want an integer"
    assert is_int(rx.get("snr")) or isinstance(rx.get("snr"), float), f"snr is {rx.get('snr')!r}"
    assert 0 <= rx["topic"] <= 255
    assert rx["fc"] >= 0 and rx["hops"] >= 0
    assert isinstance(rx.get("data"), str) and HEX_BYTES.fullmatch(rx["data"]), (
        f"data is {rx.get('data')!r}, want uppercase hex bytes"
    )
    assert rx["len"] == len(rx["data"]) // 2
