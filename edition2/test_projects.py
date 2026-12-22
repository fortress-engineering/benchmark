"""Offline compilation of trusted synthetic exports only."""

import json
import subprocess
import tempfile
import unittest
from pathlib import Path
import itertools
from campaigns.archive import canonical
from edition2.projects import PROFILES, SIZES, examples, project_tree, truth, journal


def compile_project(files, root):
    for path, text in files.items():
        dest = root / path
        dest.parent.mkdir(exist_ok=True, parents=True)
        dest.write_text(text, encoding="utf8")
    subprocess.run(["gofmt", "-w", "."], cwd=root, check=True)
    subprocess.run(
        ["go", "test", "./..."], cwd=root, check=True, stdout=subprocess.PIPE
    )
    exe = root / "project.exe"
    subprocess.run(["go", "build", "-o", str(exe), "."], cwd=root, check=True)
    return exe


def run_project(exe, commands):
    proc = subprocess.run(
        [str(exe)],
        input=b"".join(canonical(c) + b"\n" for c in commands),
        check=True,
        timeout=10,
        capture_output=True,
    )
    return proc.stdout.splitlines()


class References(unittest.TestCase):
    def test_native_oracle_and_continuity(self):
        for family, profile in itertools.product(SIZES, PROFILES):
            width = SIZES[family]
            with (
                self.subTest(family=family, profile=profile),
                tempfile.TemporaryDirectory() as tmp,
            ):
                commands = examples(family, width, 1234)
                old = compile_project(project_tree(family, profile), Path(tmp))
                old_bytes = run_project(old, commands)
                self.assertEqual(
                    list(map(json.loads, old_bytes)), truth(family, width, commands)
                )
                new = compile_project(
                    project_tree(family, profile, stage="feature"), Path(tmp)
                )
                edge = [
                    dict(ID="priority", Channel=width, Units=2, Priority=True),
                    dict(
                        ID="valid",
                        Channel=0,
                        Units=11 if family == "clinic" else 10,
                        Priority=True,
                    ),
                ]
                self.assertEqual(
                    list(map(json.loads, run_project(new, edge))),
                    truth(family, width, edge, "feature"),
                )
                extra = dict(ID="extra", Channel=1, Units=1, Priority=True)
                more = commands + [extra, extra]
                replies = run_project(new, more)
                self.assertEqual(
                    list(map(json.loads, replies)),
                    truth(family, width, more, "feature"),
                )
                report = journal(
                    commands, old_bytes, replies[:-2], replies[-2:], replies[-2:]
                )
                self.assertTrue(all(report.values()))
                reordered = [
                    json.dumps(dict(reversed(list(json.loads(t).items())))).encode()
                    for t in old_bytes
                ]
                changed = journal(commands, old_bytes, reordered, [], [])
                self.assertTrue(changed["semantic"])
                self.assertFalse(changed["byte_compatible"])

    def test_wide_replace_and_fault(self):
        for family in SIZES:
            with tempfile.TemporaryDirectory() as tmp:
                commands = examples(family, 24, 45)
                tree = project_tree(
                    family, "conventional_go", width=24, stage="replace"
                )
                exe = compile_project(tree, Path(tmp))
                self.assertEqual(
                    list(map(json.loads, run_project(exe, commands))),
                    truth(family, 24, commands),
                )
                fault = compile_project(
                    project_tree(family, "conventional_go", width=24, fault=True),
                    Path(tmp),
                )
                witness = [
                    dict(ID="limit", Channel=0, Units=10 if family == "clinic" else 9)
                ]
                self.assertNotEqual(
                    list(map(json.loads, run_project(fault, witness))),
                    truth(family, 24, witness),
                )

    def test_chain(self):
        for phase in ("policy", "handoff"):
            with tempfile.TemporaryDirectory() as tmp:
                exe = compile_project(
                    project_tree("clinic", "clean", stage=phase), Path(tmp)
                )
                commands = [
                    dict(ID="a", Units=11, Channel=0, Priority=True),
                    dict(ID="b", Units=12, Channel=1, Priority=True),
                    dict(ID="c", Units=0, Channel=0, Audit=True),
                ]
                self.assertEqual(
                    list(map(json.loads, run_project(exe, commands))),
                    truth("clinic", 3, commands, phase),
                )
