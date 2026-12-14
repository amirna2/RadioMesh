"""E2E-HUBS: the hub list in a real browser."""

from playwright.sync_api import Page, expect

from conftest import MOCK_HUB_ID


def test_hub_row(page: Page, backend, mock_hub):
    page.goto(backend.http_url)
    row = page.get_by_test_id(f"hub-{MOCK_HUB_ID}")

    expect(row).to_contain_text(mock_hub.name)
    expect(row).to_contain_text(MOCK_HUB_ID)
    expect(row).to_contain_text("online")
    expect(row).to_contain_text(mock_hub.status()["ip"])
    expect(row).to_contain_text(mock_hub.fw)

    mock_hub.kill()
    # No reload: the change must arrive as a live event.
    expect(row).to_contain_text("offline", timeout=30_000)
    expect(row).to_contain_text(mock_hub.name)


def test_no_hubs_says_what_to_do(page: Page, backend):
    page.goto(backend.http_url)
    expect(page.get_by_test_id("live")).to_have_text("live")
    expect(page.get_by_text("No hub has connected yet")).to_be_visible()
