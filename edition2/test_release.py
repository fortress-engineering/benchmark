"""Exercise a blinded registration and dry-run release without touching a model."""

import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from campaigns.archive import Archive, fingerprint
from edition2 import design, study, controller, verify, native
from edition2.operations import measure_worker, meters


class Release(unittest.TestCase):
    def test_preparation(self):
        with tempfile.TemporaryDirectory() as tmp:
            db = Archive(tmp)
            key = db.put(b"public")
            source = db.save(dict(schema="snapshot/1", files={"a.md": key}))
            hidden = db.put(b"concealed-truth-sentinel-742")
            manifest = {"a.md": ["documentation", "authored", key]}
            capacities = dict(files=20, path=100, blob=200, total=1000, output=4096)
            reserve = dict(files=2, path=2, blob=5, total=10)
            scan = controller.preflight(
                db, source, manifest, capacities, reserve, [hidden]
            )
            v = dict.fromkeys(design.COMMON, "fixed")
            v.update(
                arm="A",
                model="gpt-6.3-astra",
                effort="low",
                subscription_only=True,
                profile="clean",
                native_verified=True,
                requirements_complete=True,
                supported=True,
                tool_receipt="native",
                inventory=scan,
                source=source,
                guidance=fingerprint("info"),
                assignment=fingerprint("prompt"),
                time="comprehension",
                ceiling=900000,
                optional=False,
                editor="x",
                commands=fingerprint({}),
            )
            arms = [v, dict(v, arm="B", profile="hexagonal")]
            contrast = design.contrast("architecture", arms)
            targets = [
                dict(
                    source=source,
                    prompt="prompt",
                    task="locate",
                    guidance="info",
                    oracle=hidden,
                    arm=arm,
                    alternatives=["a"],
                    counterexamples=["b"],
                    reviewer="review",
                    exposed=False,
                    concealed=[hidden],
                    manifest=manifest,
                    reserve=reserve,
                    repeat=i,
                )
                for i in range(2)
                for arm in "AB"
            ]
            plan = design.freeze(
                db, targets, "operator", "review", ["writer"], 12, contrast
            )
            gates = {
                k: db.save(
                    dict(
                        study=plan, gate=k, passed=True, owner="review", evidence=hidden
                    )
                )
                for k in (
                    "continuity",
                    "calibration",
                    "isolation",
                    "subscription",
                    "truth_release",
                    "safety",
                )
            }
            with patch("edition2.study.client_id", return_value="fixed"):
                args = study.release(
                    db, plan, 0, arms, "architecture", gates, {}, capacities, {}
                )
                self.assertNotIn("concealed-truth-sentinel-742", str(args[-1]))
                with self.assertRaises(ValueError):
                    study.dispatch(args, "wrong", {}, None)
                with self.assertRaises(ValueError):
                    study.release(
                        db,
                        plan,
                        0,
                        arms,
                        "architecture",
                        gates,
                        {"extra": "native-go"},
                        capacities,
                        {},
                    )
                self.assertNotEqual(
                    args[0],
                    study.release(
                        db, plan, 2, arms, "architecture", gates, {}, capacities, {}
                    )[0],
                )

    def test_meter(self):
        with tempfile.TemporaryDirectory() as tmp:
            db = Archive(tmp)
            source = db.save(
                dict(schema="snapshot/1", files={"test.txt": db.put(b"test")})
            )
            measurement = measure_worker(db, source, ["cat", "test.txt"], 120)
            self.assertEqual(
                __import__("json").loads(db.read(measurement["id"]))["stdout"], "test"
            )
            summary = meters([measurement], [measurement["id"]])
            self.assertIsNone(summary["installed_bytes"]["value"])
            self.assertGreater(summary["cpu_ns"]["value"], 0)
            self.assertGreater(summary["peak_bytes"]["value"], 0)

    def test_broken_copy(self):
        with tempfile.TemporaryDirectory() as tmp:
            a, b = [Archive(Path(tmp) / s) for s in "ab"]
            ref = a.put(b"untouched")
            b.put(b"untouched")
            self.assertEqual(verify.shelves(a.root, b.root)["files"], 1)
            b.path(ref).write_bytes(b"broken drill")
            with self.assertRaises(ValueError):
                verify.shelves(a.root, b.root)

    def test_skip_and_incomplete(self):
        events = [
            dict(Package="a", Test="TestX", Action=action) for action in ["run", "pass"]
        ]
        events.append(dict(Package="a", Action="pass"))
        self.assertTrue(native.events_ok(events, [("a", "TestX")]))
        for bad in [("a", "TestX/skipped"), ("b", "TestX")]:
            self.assertFalse(native.events_ok(events, [bad]))
        events.append(dict(Package="a", Test="TestX", Action="skip"))
        self.assertFalse(native.events_ok(events, [("a", "TestX")]))
