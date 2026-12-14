"""E2E-LIVE: frames arriving, and the page recovering from a lost connection."""

from playwright.sync_api import Page, expect

from conftest import MOCK_HUB_ID


def test_frames_arrive(page: Page, backend, mock_hub):
    page.goto(backend.http_url)
    expect(page.get_by_test_id("live")).to_have_text("live")
    expect(page.get_by_test_id(f"hub-{MOCK_HUB_ID}")).to_be_visible()

    sent = mock_hub.send_frame("0000AB01")
    row = page.locator(f'[data-testid="frame"][data-src="{sent["src"]}"][data-fc="{sent["fc"]}"]')
    expect(row).to_be_visible(timeout=2_000)
    for text in (sent["src"], "0x10", f'{sent["rssi"]} dBm', sent["data"]):
        expect(row).to_contain_text(text)


def test_newest_first_and_capped(page: Page, backend, mock_hub):
    page.goto(backend.http_url)
    expect(page.get_by_test_id("live")).to_have_text("live")

    sent = [mock_hub.send_frame("0000AB01") for _ in range(105)]
    rows = page.get_by_test_id("frames").get_by_test_id("frame")
    expect(rows.first).to_have_attribute("data-fc", str(sent[-1]["fc"]), timeout=5_000)
    expect(rows).to_have_count(100)
    expect(rows.last).to_have_attribute("data-fc", str(sent[5]["fc"]))


def test_reconnect(page: Page, backend, mock_hub):
    page.goto(backend.http_url)
    indicator = page.get_by_test_id("live")
    row = page.get_by_test_id(f"hub-{MOCK_HUB_ID}")
    expect(indicator).to_have_text("live")
    expect(row).to_contain_text("online")

    backend.stop()
    expect(indicator).to_have_text("reconnecting", timeout=5_000)
    backend.start()

    expect(indicator).to_have_text("live", timeout=10_000)
    expect(row).to_be_visible()
    # The mock reconnects by itself, as a real hub does, and is shown online again.
    expect(row).to_contain_text("online", timeout=15_000)
    expect(row).not_to_contain_text("offline")
