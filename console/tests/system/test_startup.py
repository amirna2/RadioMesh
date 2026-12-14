"""Starting rmconsole when one of its ports is taken."""

import socket
import subprocess

import pytest

from conftest import RMCONSOLE, free_port


@pytest.mark.parametrize(("taken", "flag"), [("http", "--http"), ("mqtt", "--mqtt")])
def test_port_in_use_says_what_to_do(tmp_path, taken, flag):
    """The operator is told which address is taken and which flag changes it."""
    ports = {"http": free_port(), "mqtt": free_port()}
    with socket.socket() as other:
        other.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        other.bind(("127.0.0.1", ports[taken]))
        other.listen()

        result = subprocess.run(
            [
                str(RMCONSOLE),
                "--http", f"127.0.0.1:{ports['http']}",
                "--mqtt", f"127.0.0.1:{ports['mqtt']}",
                "--data", str(tmp_path),
            ],
            capture_output=True, text=True, timeout=10, check=False,
        )

    assert result.returncode != 0
    assert f"127.0.0.1:{ports[taken]}" in result.stderr
    assert "already in use by another program" in result.stderr
    assert f"{flag} " in result.stderr, f"the message does not name {flag}"
