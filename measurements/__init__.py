"""Auditable measurement instruments. No product access or live dispatch."""

from math import isfinite


def require(ok, message):
    if not ok:
        raise ValueError(message)


def finite(x):
    return type(x) in (float, int) and isfinite(x)
