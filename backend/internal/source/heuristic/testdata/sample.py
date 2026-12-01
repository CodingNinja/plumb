"""Frame decoding helpers."""
import os

MAX_FRAME = 8
_private = 1

# Decode a frame.
def decode(data: bytes, *, strict: bool = False) -> dict:
    """Decode bytes into a dict.

    Raises ValueError on short input.
    """
    def inner():
        return {"a": 1}
    if len(data) < 4:
        raise ValueError("short")
    return inner()


@dataclass
class Frame(Base):
    """One frame."""

    kind = "can"

    def __init__(self, ident, payload):
        self.ident = ident

    async def send(self,
                   transport,
                   timeout=1.0):
        await transport.write(self)

    def _helper(self): pass


def test_decode_short():
    assert decode(b"") is None
