"""CT-STATUS: the hub's status message (hub contract section 4)."""

REQUIRED = {
    "online": bool,
    "contract": int,
    "name": str,
    "fw": str,
    "ip": str,
    "up": int,
    "inclusion": str,
    "dropped": int,
}


def has_type(value, expected) -> bool:
    if expected is int:
        return isinstance(value, int) and not isinstance(value, bool)
    return isinstance(value, expected)


def test_status_fields(hub_under_test, observer):
    topic = hub_under_test.topic("status")
    msg = observer.wait_for(lambda m: m.topic == topic, 10, f"a message on {topic}")
    status = msg.json()

    assert isinstance(status, dict)
    for field, expected in REQUIRED.items():
        assert field in status, f"required field {field!r} is missing"
        assert has_type(status[field], expected), f"{field!r} is {status[field]!r}"
    assert status["online"] is True
    assert status["contract"] == 1
    assert status["up"] >= 0 and status["dropped"] >= 0
    if "wifiRssi" in status:
        assert has_type(status["wifiRssi"], int)


def test_status_retained(hub_under_test, observer, make_observer):
    topic = hub_under_test.topic("status")
    observer.wait_for(lambda m: m.topic == topic, 10, f"a message on {topic}")

    late = make_observer()
    msg = late.wait_for(lambda m: m.topic == topic, 10, f"a retained message on {topic}")
    assert msg.retained, "a subscriber arriving later did not get the status as retained"
    assert msg.json()["online"] is True
