"""A simulated mesh device behind a mock hub."""

STANDARD_DEVICE = 2  # RadioMesh MeshDeviceType::STANDARD


class MockDevice:
    """One mesh device. The hub it belongs to publishes its frames."""

    def __init__(
        self,
        device_id: str,
        interval_s: float = 10.0,
        topic: int = 0x10,
        rssi: int = -70,
        snr: float = 9.0,
        hops: int = 0,
        last_hop: str | None = None,
        payload: bytes = b"\x00" * 14,
    ):
        self.device_id = device_id
        self.interval_s = interval_s
        self.topic = topic
        self.rssi = rssi
        self.snr = snr
        self.hops = hops
        self.last_hop = last_hop or device_id
        self.payload = payload
        self.fc = 0  # the first frame carries 1, as on a real node

    def next_frame(self, hub_id: str) -> dict:
        """The rx message for this device's next frame (contract section 5)."""
        self.fc += 1
        return {
            "src": self.device_id,
            "dst": hub_id,
            "topic": self.topic,
            "devType": STANDARD_DEVICE,
            "hops": self.hops,
            "lastHop": self.last_hop,
            "fc": self.fc,
            "rssi": self.rssi,
            "snr": self.snr,
            "len": len(self.payload),
            "data": self.payload.hex().upper(),
        }
