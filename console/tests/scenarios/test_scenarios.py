"""The scenario files run on the mock; the runner reports failures and prompts usefully."""

from pathlib import Path

import pytest

from conftest import MOCK_HUB_ID
from consoleclient import get_hubs
from scenarios.runner import ScenarioError, main, run_scenario

HERE = Path(__file__).parent
SCENARIOS = sorted(HERE.glob("*.yaml"))


def write(tmp_path, text: str) -> Path:
    path = tmp_path / "scenario.yaml"
    path.write_text(text)
    return path


@pytest.mark.parametrize("path", SCENARIOS, ids=lambda p: p.stem)
def test_all_scenarios_on_mock(path, backend):
    run_scenario(path, backend, "mock")


def test_there_is_at_least_one_scenario():
    assert SCENARIOS


def test_failed_expectation_reports_step(tmp_path, backend):
    path = write(tmp_path, """
name: silent device
hub: { id: "A1B2C3D4" }
devices:
  - { id: "0000AB01", interval_s: 1 }
steps:
  - power_on: hub
  - expect_hub: { online: true, within_s: 5 }
  - expect_frames: { device: "0000AB01", at_least: 3, within_s: 1 }
""")
    with pytest.raises(ScenarioError) as failure:
        run_scenario(path, backend, "mock")
    message = str(failure.value)
    assert "step 3" in message
    assert "at least 3 frame(s) from 0000AB01 within 1 s, got 0" in message


def test_real_target_prompts(tmp_path, backend, monkeypatch, capsys):
    asked = []
    monkeypatch.setattr("builtins.input", lambda: asked.append(True) or "")
    path = write(tmp_path, """
hub: { id: "A1B2C3D4" }
steps:
  - power_on: hub
""")
    run_scenario(path, backend, "real")

    assert asked == [True]
    assert ">>> Power on hub A1B2C3D4 now, then press Enter" in capsys.readouterr().out
    assert get_hubs(backend) == [], "a mock hub was started for the real target"


@pytest.mark.parametrize(
    ("text", "expected"),
    [
        ("hub: { id: 00001234 }\nsteps: [{power_on: hub}]", "in quotes"),
        ("hub: { id: \"A1B2C3D4\" }\nsteps: []", "non-empty list"),
        ("hub: { id: \"A1B2C3D4\" }\nsteps: [{dance: hub}]", "unknown step kind 'dance'"),
        ("hub: { id: \"A1B2C3D4\" }\nsteps: [{power_on: \"0000AB09\"}]", "not listed under"),
        ("hub: { id: \"A1B2C3D4\" }\nsteps: [{expect_hub: {online: true}}]", "within_s"),
        ("- just\n- a list", "a scenario is a mapping"),
    ],
)
def test_invalid_scenarios_are_explained(tmp_path, backend, text, expected):
    with pytest.raises(ScenarioError, match=expected):
        run_scenario(write(tmp_path, text), backend, "mock")


def test_command_line(backend, capsys):
    path = str(HERE / "m1_frames_live.yaml")
    args = [path, "--http", backend.http_url, "--mqtt", f"{backend.mqtt_host}:{backend.mqtt_port}"]
    assert main(args) == 0
    assert "PASSED" in capsys.readouterr().out
    assert [h["id"] for h in get_hubs(backend)] == [MOCK_HUB_ID]
