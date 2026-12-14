"""Run a mock hub from the command line.

    uv run python -m mockhub --hub A1B2C3D4 --devices 3 --interval 2
"""

import argparse
import re
import signal
import threading

from . import MockDevice, MockHub


def main() -> None:
    parser = argparse.ArgumentParser(prog="mockhub", description="A mock RadioMesh hub.")
    parser.add_argument("--host", default="127.0.0.1", help="broker host (default 127.0.0.1)")
    parser.add_argument("--port", type=int, default=1883, help="broker port (default 1883)")
    parser.add_argument("--hub", default="A1B2C3D4", help="hub ID, 8 uppercase hex digits")
    parser.add_argument("--name", default="MockHub", help="hub name")
    parser.add_argument("--devices", type=int, default=1, help="number of simulated devices")
    parser.add_argument("--interval", type=float, default=10.0, help="seconds between frames")
    args = parser.parse_args()

    if not re.fullmatch(r"[0-9A-F]{8}", args.hub):
        parser.error("--hub must be 8 uppercase hex digits")
    if not 0 <= args.devices <= 255:
        parser.error("--devices must be between 0 and 255")

    devices = [
        MockDevice(f"0000AB{n:02X}", interval_s=args.interval, rssi=-60 - 5 * n)
        for n in range(1, args.devices + 1)
    ]
    hub = MockHub(args.hub, args.host, args.port, name=args.name, devices=devices)
    hub.start()
    print(
        f"mock hub {args.hub} connected to {args.host}:{args.port} with {len(devices)} "
        f"device(s), one frame every {args.interval:g} s each. Ctrl-C stops it.",
        flush=True,
    )

    done = threading.Event()
    signal.signal(signal.SIGINT, lambda *_: done.set())
    signal.signal(signal.SIGTERM, lambda *_: done.set())
    done.wait()
    hub.stop()
    print("mock hub stopped", flush=True)


if __name__ == "__main__":
    main()
