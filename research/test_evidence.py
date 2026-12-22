"""Offline controls for the all-profile evidence join."""

from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase
from unittest.mock import patch

from campaigns.archive import canonical
from research.evidence import reviews
from federation.classification import ratios


class ReviewTests(TestCase):
    def test_independent_coverage(self):
        name = "federation/host/adapter.go"
        original = "1" * 64
        with (
            TemporaryDirectory() as temp,
            patch("research.evidence.production", return_value={name: original}),
        ):
            root = Path(temp)

            def write(scope, pin, finding):
                path = root / (scope + "-host.json")
                item = dict(sha256=pin, role="transport", assessment=finding)
                path.write_bytes(
                    canonical(dict(profile="host", findings=[], files={name: item}))
                )

            write("architecture", original, "reachable shared driver")
            write("integrity", original, "reachable shared driver")
            with self.assertRaisesRegex(ValueError, "duplicate review"):
                reviews(root)
            write("integrity", "2" * 64, "different bytes")
            with self.assertRaises((ValueError, KeyError)):
                reviews(root)
            write("integrity", original, " ")
            with self.assertRaises(ValueError):
                reviews(root)
            write("integrity", original, "no business rules in router")
            self.assertEqual(reviews(root)["files"], 1)

    def test_scope_margin_requires_every_dimension(self):
        base = dict(R=10, L=10, T=10, H=10)
        case = dict(R=99, L=15, T=15, H=14)
        checks = ratios(case, base)
        self.assertTrue(all(checks["1.25"].values()))
        self.assertFalse(checks["1.5"]["H"])
        self.assertTrue(checks["1.5"]["L"])
        self.assertFalse(checks["2"]["T"])
