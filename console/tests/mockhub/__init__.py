"""A mock RadioMesh hub.

It implements the hub contract (docs/companion-app/02-hub-contract.md) from the document
alone and shares no code with the console backend.
"""

from .device import MockDevice
from .hub import MockHub

__all__ = ["MockDevice", "MockHub"]
