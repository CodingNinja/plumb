"""Helpers for trimming."""

import os

MAX_TRIM = 64
_private_limit = 3


class TrimEngine(Base):
    """A trim engine.

    It keeps state between calls.
    """

    level = 0

    def __init__(self, level):
        self.level = level

    def apply(self, amount: int) -> int:
        """Applies a trim."""
        return self.level + amount

    def _reset(self):
        # Reset the level.
        self.level = 0

    @property
    def doubled(self):
        return self.level * 2

    class Config:
        depth = 1


# A comment above a function is not its docstring.
def load(path: str) -> str:
    """Loads a file."""
    with open(path) as f:
        return f.read()


async def fetch(url):
    return url


def _helper():
    pass
