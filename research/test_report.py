"""Private report contract checks with synthetic data only."""

import json
import tempfile
import unittest
from pathlib import Path

from research.report import ROOT, build, unique_fields, validate


def observation(**changes):
    return (
        dict(
            stage="example",
            scale="tiny",
            arm="fixture",
            task="test/1",
            metric="samples",
            unit="items",
            status="observed",
            value=0,
            uncertainty=dict(method="exact"),
            evidence=["c" * 64],
        )
        | changes
    )


def example(*rows, **changes):
    return (
        dict(
            schema="research-report/1",
            family="current",
            kind="inventory",
            study="Synthetic fixture",
            protocol="a" * 64,
            revision="b" * 40,
            rows=list(rows) or [observation()],
        )
        | changes
    )


class ReportTests(unittest.TestCase):
    def test_standalone_export(self):
        special = r'</ScRiPt><img src=x> & "\u003c" α'
        data = example(observation(task=special), study=special)
        with tempfile.TemporaryDirectory() as folder:
            path = build(data, Path(folder) / "first")
            page = path.read_text(encoding="utf-8")
            sidecar = path.with_name("findings.json").read_bytes()
            self.assertEqual(data, json.loads(sidecar))
            self.assertNotIn("<img", page)
            self.assertNotIn("innerHTML", page)
            payload = page.split('type="application/json">')[1].split("</script>")[0]
            self.assertEqual(data, json.loads(payload))
            self.assertNotIn("src=", page.split("</script>")[1])
            second = build(data, Path(folder) / "second")
            self.assertEqual(path.read_bytes(), second.read_bytes())
            with self.assertRaises(FileExistsError):
                build(example(), path.parent)
            self.assertEqual(sidecar, path.with_name("findings.json").read_bytes())

    def test_scored(self):
        interval = dict(method="interval", low=-2.5, high=1, label="synthetic interval")
        rows = [observation(value=-1, uncertainty=interval)]
        for status in (
            "missing",
            "invalid",
            "blocked-parent",
            "blocked-card",
            "inapplicable",
            "undefined",
            "blocked",
            "unavailable",
        ):
            uncertainty = (
                dict(interval, method="bounds")
                if status == "missing"
                else dict(method="unavailable")
            )
            rows.append(
                observation(
                    task=status, status=status, value=None, uncertainty=uncertainty
                )
            )
        validate(example(*rows, kind="scored", family="historical"))

    def test_identity_and_scope(self):
        for data in (
            example(schema="unknown"),
            example(study=""),
            example(revision="abcde"),
            example(protocol="z" * 64),
            example(kind="mixed"),
            example(family="combined"),
            example(attachments={}),
            example(observation(family="historical")),
            example(observation(), observation(value=1)),
            example(observation(), observation(stage="later", unit="files")),
            example(observation(evidence=[])),
            example(observation(evidence=["d" * 64] * 2)),
            example(observation(evidence=["broken"])),
            example(observation(task="one\ntwo")),
        ):
            with self.subTest(data=data), self.assertRaises(ValueError):
                validate(data)
        with self.assertRaises(ValueError):
            json.loads('{"study":1,"study":2}', object_pairs_hook=unique_fields)

    def test_undefined_and_nonfinite_values(self):
        interval = dict(method="interval", low=1, high=2, label="example")
        for row in (
            observation(value=None),
            observation(value=True),
            observation(value=float("nan")),
            observation(value=float("-inf")),
            observation(value=2**53),
            observation(status="invalid"),
            observation(status="missing", value=None),
            observation(status="other"),
            observation(uncertainty=interval),
            observation(uncertainty=dict(interval, low=3)),
            observation(uncertainty=dict(interval, low=False)),
            observation(uncertainty=dict(interval, method="unknown")),
            observation(uncertainty=dict(method="bounds")),
            observation(status="missing", value=None, uncertainty=interval),
        ):
            with self.subTest(row=row), self.assertRaises(ValueError):
                validate(example(row))

    def test_fail_before_writing(self):
        with tempfile.TemporaryDirectory() as folder:
            destination = Path(folder) / "report"
            with self.assertRaises(ValueError):
                build(example(observation(extra="field")), destination)
            self.assertFalse(destination.exists())
        with self.assertRaisesRegex(ValueError, "tracked report path"):
            build(example(), ROOT / "research")


if __name__ == "__main__":
    unittest.main()
