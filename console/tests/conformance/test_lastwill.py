"""CT-LASTWILL: a hub that vanishes is reported offline (hub contract section 1)."""

import pytest


def test_offline_on_abrupt_disconnect(hub_under_test, observer, make_observer):
    if hub_under_test.is_real:
        print(f"\n>>> CT-LASTWILL needs hub {hub_under_test.hub_id} unplugged by hand.")
        pytest.skip("manual step on a real hub; the scenario runner covers it")

    topic = hub_under_test.topic("status")
    observer.wait_for(lambda m: m.topic == topic and m.json().get("online") is True, 10,
                      "the hub's online status")
    hub_under_test.mock.kill()

    msg = observer.wait_for(
        lambda m: m.topic == topic and m.json() == {"online": False}, 30,
        "the last-will on the status topic",
    )
    assert msg.payload == b'{"online":false}'

    # The last-will is retained: a subscriber arriving later sees the hub as offline.
    late = make_observer()
    got = late.wait_for(lambda m: m.topic == topic, 10, "the retained last-will")
    assert got.retained and got.json() == {"online": False}
