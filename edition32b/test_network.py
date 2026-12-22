"""Offline regression checks without a prior private evidence shelf."""

from pathlib import Path
import re
import tempfile
import unittest

from .build import ARMS, ROOT, project
from .changes import change_set
from .collisions import history
from .custody import pack, restore, verify
from .limits import witnesses
from .mutations import sites, core
from .properties import population
from .recovery import scenarios
from .scale import portfolio, responsibilities
from .study import coverage, scope


class Network(unittest.TestCase):
    def test_complete_projection(self):
        with tempfile.TemporaryDirectory() as work:
            for arm in ARMS:
                target = Path(work) / arm
                files = project(arm, target)
                self.assertIn("network/main.go", files)
                self.assertTrue(
                    all(
                        k.startswith("network/")
                        and (k.endswith(".go") or k.endswith("go.mod"))
                        for k in files
                    )
                )
                self.assertEqual(
                    (target / "network/main.go").read_bytes(),
                    (ROOT / arm / "main.go").read_bytes(),
                )

    def test_public_oracles(self):
        names = set()
        observed = set()
        for name, seq in portfolio():
            with self.subTest(name=name):
                self.assertNotIn(name, names)
                names.add(name)
                answers = history(seq)
                for c, x in zip(seq, answers, strict=True):
                    if x["Code"] == "ok":
                        observed.add(c["Service"] + "." + c["Op"])
        self.assertEqual(
            set(responsibilities()) - observed, {"warehouse.dock", "warehouse.adjust"}
        )
        self.assertEqual(len(list(witnesses())), 6)
        self.assertEqual(population(0), population(0))

    def test_sites(self):
        for arm in ARMS:
            candidates = list(sites(arm)) + list(core(arm))
            self.assertEqual(len({c[1] for c in candidates}), 26)
            anchors = [(c[2], c[3]) for c in candidates if c[3]]
            anchors.extend((p, r) for p, r, _ in change_set(arm).values())
            for path, pattern in anchors:
                data = (ROOT / arm / path).read_text(encoding="utf8")
                self.assertEqual(
                    len(re.findall(pattern, data)), 1, (arm, path, pattern)
                )

    def test_no_collisions(self):
        names = [n for n, _, _ in scenarios()]
        self.assertEqual(len(names), len(set(names)))
        self.assertEqual(scope(coverage())["authorized_slots"], 0)

    def test_custody(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            archive = root / "study.zip"
            dest = root / "restored"
            key = pack({"source/contract.md": ROOT / "contract.md"}, archive)
            data = restore(archive, key, dest)
            (dest / "source/contract.md").write_bytes(b"new")
            with self.assertRaises(ValueError):
                verify(dest, data)
            with archive.open("ab") as f:
                f.write(b"extra")
            with self.assertRaises(ValueError):
                restore(archive, key, root / "corrupt")
            with self.assertRaises(ValueError):
                pack({"../escape": ROOT / "contract.md"}, root / "bad.zip")
