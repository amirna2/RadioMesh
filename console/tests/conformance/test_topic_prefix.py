"""CT-TOPIC-PREFIX: a hub publishes only on its contract topics (hub contract section 3)."""

import re
import time


def test_only_contract_topics(hub_under_test, observer):
    allowed = re.compile(
        rf"radiomesh/v1/{hub_under_test.hub_id}/(status|rx|inclusion|cmd/result)"
    )
    time.sleep(10)

    topics = {m.topic for m in observer.snapshot()}
    assert topics, "the hub published nothing in 10 s"
    stray = sorted(t for t in topics if not allowed.fullmatch(t))
    assert not stray, f"topics outside the contract: {stray}"
