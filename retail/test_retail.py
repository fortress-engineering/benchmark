"""Fast offline controls. No private archive, Go toolchain or network required."""

from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

from campaigns.archive import identity
from .exports import ARMS, SCALES, ROOT, acquire, export, render
from .oracle import trace, invariants
from .qualify import BASELINE, histories, inventory, verify_source


def sale():
    return [
        dict(Op="account", Customer="buyer", Active=True),
        dict(Op="list", SKU="item", Price=105),
        dict(Op="restock", SKU="item", Units=11),
        dict(Op="place", SKU="item", Customer="buyer", ID="order", Units=11),
        dict(Op="pay", ID="order"),
        dict(Op="ship", ID="order"),
    ]


class ExportTests(unittest.TestCase):
    def test_standalone(self):
        with TemporaryDirectory() as tmp:
            for scale in SCALES:
                for arm in ARMS:
                    root = ROOT / scale / arm
                    self.assertEqual(
                        (root / "go.mod").read_text().splitlines()[0], "module orders"
                    )
                    self.assertFalse(list(root.rglob("*.json")))
                    self.assertEqual(
                        sum(
                            not p.name.endswith("_test.go") for p in root.rglob("*.go")
                        ),
                        BASELINE[scale]["original"][arm]["production_files"],
                    )
            for arm in ARMS:
                path = export(None, "small", arm, Path(tmp) / arm)
                data = inventory(path)
                verify_source(data, "small", arm)
                data["main.go"] = identity(b"changed")
                with self.assertRaisesRegex(ValueError, "source drift"):
                    verify_source(data, "small", arm)
                with self.assertRaises(FileExistsError):
                    export(None, "small", arm, path)

    def test_acquire_installs_only_verified_bytes(self):
        raw = b"pinned release"
        pins = {"address": ("addressing", "abc", identity(raw))}
        with (
            TemporaryDirectory() as tmp,
            patch("retail.exports.PINS", pins),
            patch("retail.exports.urlopen") as fetch,
        ):
            read = fetch.return_value.__enter__.return_value.read
            target = Path(tmp) / "address.zip"
            read.return_value = raw + b"changed"
            with self.assertRaisesRegex(ValueError, "archive"):
                acquire(tmp)
            self.assertFalse(target.exists())
            read.return_value = raw
            acquire(tmp)
            self.assertEqual(target.read_bytes(), raw)
            acquire(tmp)
            self.assertEqual(fetch.call_count, 2)

    def test_invalid_inputs(self):
        for scale, arm in [("other", ARMS[0]), ("small", "../moderate")]:
            with self.assertRaises(ValueError):
                render(None, scale, arm)
        with TemporaryDirectory() as tmp, patch("retail.exports.urlopen") as request:
            cache = Path(tmp)
            (cache / "address.zip").write_bytes(b"unrecognized")
            with self.assertRaisesRegex(ValueError, "archive"):
                acquire(cache)
            with self.assertRaisesRegex(ValueError, "archive"):
                export(cache, "moderate", ARMS[0], cache / "out")
            self.assertFalse((cache / "out").exists())
            request.assert_not_called()
            (cache / "small.jsonl").write_text("[]\n")
            (cache / "small-cuts.json").write_text("{}")
            with self.assertRaisesRegex(ValueError, "histories"):
                histories(None, cache, "small")


class OracleTests(unittest.TestCase):
    def test_service_and_scale_boundary(self):
        cmds = sale() + [
            dict(
                Op="warrant", Work=dict(ID="order", Key="w", Actor="a", Day=3, Units=11)
            ),
            dict(Op="validate", Work=dict(Key="w", Actor="a")),
            dict(Op="advance", Day=3),
            dict(Op="validate", Work=dict(Key="w", Actor="b")),
            dict(Op="advance", Day=4),
            dict(Op="replace", Work=dict(Key="w", Units=11)),
            dict(Op="replace", Work=dict(Key="w", Units=11)),
            dict(Op="depot", Work=dict(Key="site", Limit=100)),
        ]
        for scale in SCALES:
            results = trace(scale, {}, cmds)
            codes = [o["Code"] for o in results]
            self.assertEqual(codes[:7], ["ok"] * 7)
            self.assertEqual(
                codes[7:-1], ["forbidden", "ok", "ok", "ok", "ok", "conflict"]
            )
            self.assertEqual(
                codes[-1], "unknown_operation" if scale == "small" else "ok"
            )
            self.assertEqual(results[6]["State"]["Warranties"]["w"]["Status"], "open")
            self.assertEqual(
                results[-1]["State"]["Warranties"]["w"]["Status"], "replaced"
            )
            self.assertEqual(results[-1]["State"]["Revenue"], 1040)
            self.assertEqual(results[-1]["State"]["Products"]["item"]["Stock"], 0)

    def test_balances_and_reversal(self):
        cmds = sale() + [
            dict(
                Op="terms",
                Work=dict(Customer="buyer", Currency="EUR", Day=3, Limit=100),
            ),
            dict(Op="rate", Work=dict(Currency="EUR", Rate=150)),
            dict(
                Op="offer", Work=dict(Customer="buyer", ID="order", Amount=3, Key="q")
            ),
            dict(Op="bill", Work=dict(Key="q")),
            dict(Op="rate", Work=dict(Currency="EUR", Rate=100)),
            dict(Op="deposit", Work=dict(Customer="buyer", Amount=3, Key="cash")),
            dict(Op="match", Work=dict(Key="a", Ref="q", From="cash", Amount=1)),
            dict(Op="unmatch", Work=dict(Key="a")),
        ]
        rows = trace("moderate", {}, cmds)
        self.assertTrue(all(r["Code"] == "ok" for r in rows))
        end = rows[-1]["State"]
        self.assertEqual([entry["Debtors"] for entry in end["Journal"]], [5, 0, -2, 2])
        self.assertEqual([entry["FX"] for entry in end["Journal"]], [0, 0, 1, -1])
        self.assertEqual(end["Invoices"]["q"]["Open"], 3)
        end["Journal"][-1]["Bank"] = 1
        with self.assertRaisesRegex(ValueError, "posting balance"):
            invariants(end)

    def test_failed_reservation_releases_all_materials(self):
        def work(op, **fields):
            return dict(Op=op, Work=fields)

        cmds = [dict(Op="list", SKU=k, Price=10) for k in ("A", "B", "C")] + [
            work("depot", Key="site", Limit=100),
            work(
                "inbound",
                Key="bin",
                Ref="lot",
                To="site",
                SKU="A",
                Day=3,
                Units=1,
                Amount=2,
            ),
            work(
                "grant",
                Role="admin",
                Actor="a",
                From="site",
                Key="g",
                To="p",
                Ref="planner",
                Day=1,
            ),
            *[
                work(
                    "component",
                    Actor="e",
                    Role="engineer",
                    Key=k,
                    SKU="C",
                    Ref=k,
                    Units=1,
                )
                for k in ("A", "B")
            ],
            work("plan", Actor="p", From="site", SKU="C", Key="job", Units=1),
        ]
        rows = trace("moderate", {}, cmds)
        self.assertTrue(all(r["Code"] == "ok" for r in rows[:-1]))
        self.assertEqual(rows[-1]["Code"], "capacity")
        self.assertEqual(rows[-1]["State"], rows[-2]["State"])
        self.assertEqual(rows[-1]["State"]["Bins"]["bin"]["Held"], 0)


if __name__ == "__main__":
    unittest.main()
