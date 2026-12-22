"""Offline controls for native assessment. No submitted source runs on the host."""

import json
import unittest
from pathlib import PurePosixPath
from types import SimpleNamespace
from unittest.mock import patch

from campaigns.archive import Archive, fingerprint, identity
from campaigns.native import PARSER, assess
from execution.sandbox import InfrastructureError
from trials.workspace import CAPACITY


def stream(pkg, tests):
    end = "fail" if "fail" in tests.values() else "pass" if tests else "skip"
    yield dict(Package=pkg, Action="start")
    for name, result in tests.items():
        yield dict(Package=pkg, Action="run", Test=name)
        yield dict(Package=pkg, Action=result, Test=name)
    yield dict(Package=pkg, Action=end)


class Memory(Archive):
    """Use the archive record and snapshot readers without hard links or fsync."""

    def __init__(self):
        self.blobs = {}

    def put(self, data):
        key = identity(data)
        self.blobs[key] = data
        return key

    def read(self, key):
        return self.blobs[key]

    def path(self, key):
        return SimpleNamespace(
            stat=lambda: SimpleNamespace(st_size=len(self.read(key)))
        )


class Native(unittest.TestCase):
    def setUp(self):
        self.db = Memory()
        self.files = {
            "go.mod": b"module orders",
            "main.go": b"package orders",
            "old_test.go": b"package orders",
            "util/util.go": b"package util",
            "network/go.mod": b"module network",
            "network/main.go": b"package network",
            "network/old_test.go": b"package network",
        }
        self.base = self.save(self.files)
        self.added = b"package orders\nfunc TestNew(t *testing.T) {}"
        self.solution = self.files | {
            "main.go": b"package orders // fixed",
            "new_test.go": self.added,
        }
        self.candidate = self.save(self.solution)
        self.control = self.base
        self.receipts = []
        self.alter = lambda stage, root, op, raw: None
        worker = patch("campaigns.native.execute", self.worker)
        worker.start()
        self.addCleanup(worker.stop)

    def save(self, files):
        return self.db.save(
            dict(
                schema="snapshot/1", files={p: self.db.put(b) for p, b in files.items()}
            )
        )

    def worker(self, db, source, argv, seconds, capacity):
        self.assertEqual(seconds, 180)
        self.assertEqual(capacity, CAPACITY["output"])
        self.assertEqual(argv[:2], ["go", "-C"])
        root, op = argv[2:4]
        files = db.snapshot(source)
        stage = (
            "base"
            if source == self.base
            else "clean"
            if source == self.candidate
            else "fault"
        )
        raw = dict(
            source=source,
            command=argv,
            exit=0,
            reason=None,
            stdout="",
            stderr="",
            image="pinned",
            container=str(len(self.receipts)),
        )
        pkg = "orders" if root == "." else "network"
        rows = []
        if op == "run":
            stage = "parser"
            self.assertEqual(db.read(files["main.go"]), PARSER)
            self.assertEqual(
                set(files), {"main.go", "go.mod", db.put(self.added) + ".txt"}
            )
            rows.append(dict(file=db.put(self.added) + ".txt", tests=["TestNew"]))
        elif op == "list":
            self.assertEqual(argv[5:], [".", "./util"] if root == "." else ["."])
            rows.append(
                dict(
                    Dir=str(PurePosixPath("/src") / root),
                    ImportPath=pkg,
                    GoFiles=["main.go"],
                    TestGoFiles=[
                        PurePosixPath(p).name
                        for p in files
                        if p.endswith("_test.go")
                        and str(PurePosixPath(p).parent) == root
                    ],
                )
            )
            if root == ".":
                rows.append(
                    dict(Dir="/src/util", ImportPath="orders/util", GoFiles=["util.go"])
                )
        elif op == "test":
            self.assertEqual(argv[4:6], ["-json", "-count=1"])
            tests = dict(TestOld="pass", TestChild="skip")
            if str(PurePosixPath(root) / "new_test.go") in files:
                tests["TestNew"] = "fail" if stage == "fault" else "pass"
                raw["exit"] = int(stage == "fault")
            rows.extend(stream(pkg, tests))
            if root == ".":
                rows.extend(stream("orders/util", {}))
        else:
            self.assertIn(op, ("build", "vet"))
        raw["stdout"] = "\n".join(map(json.dumps, rows))
        self.alter(stage, root, op, raw)
        self.receipts.append(raw)
        return raw

    def judge(self, module="."):
        return assess(self.db, self.base, self.candidate, self.control, module)

    def change(self, phase, operation, root=".", **updates):
        def alter(stage, directory, op, raw):
            if (stage, directory, op) == (phase, root, operation):
                raw.update(updates)

        self.alter = alter

    def test_positive_and_replay(self):
        for control in (
            self.base,
            self.save(self.files | {"main.go": b"package orders // mutant"}),
        ):
            self.control = control
            self.receipts.clear()
            result = self.judge()
            self.assertTrue(result["passed"] and result["sensitive"], result)
            self.assertEqual(
                result["witnesses"], [["orders", "TestNew", "new_test.go"]]
            )
            self.assertEqual(
                self.db.snapshot(result["replay"]),
                self.db.snapshot(control) | {"new_test.go": self.db.put(self.added)},
            )
            self.assertEqual(
                [json.loads(self.db.read(k)) for k in result["receipts"]], self.receipts
            )
            self.assertEqual(len(self.receipts), 19)
            self.db.save(result)

    def test_wrong_module_and_no_test(self):
        for result in (
            self.judge("network"),
            assess(self.db, self.base, self.base, self.base, "."),
        ):
            self.assertTrue(result["passed"])
            self.assertFalse(result["sensitive"])

    def test_nested_target(self):
        self.added = self.added.replace(b"orders", b"network")
        self.candidate = self.save(
            self.files
            | {
                "network/main.go": b"package network // fixed",
                "network/new_test.go": self.added,
            }
        )
        result = self.judge("network")
        self.assertTrue(result["passed"] and result["sensitive"], result)
        self.assertEqual(
            result["witnesses"], [["network", "TestNew", "network/new_test.go"]]
        )
        self.assertEqual(
            [r["command"][2] for r in self.receipts[-2:]], ["network", "network"]
        )

    def test_unchanged_controls(self):
        for path in ("network/old_test.go", "go.mod", "go.work", "go.sum"):
            self.candidate = self.save(self.solution | {path: b"drift"})
            self.assertFalse(self.judge()["passed"])
        self.candidate = self.save(self.solution | {"_hidden.go": b"package orders"})
        self.assertFalse(self.judge()["passed"])

    def test_every_command_and_module(self):
        for op in ("list", "test", "build", "vet"):
            self.change("clean", op, "network", exit=1)
            self.assertFalse(self.judge()["passed"], op)

    def test_qualified_old_test_required(self):
        for tests in (dict(TestChild="skip"), dict(TestChild="skip", TestOld="skip")):
            self.change(
                "clean",
                "test",
                "network",
                stdout="\n".join(map(json.dumps, stream("network", tests))),
            )
            self.assertFalse(self.judge()["passed"])

    def test_events_cannot_replace_declarations(self):
        for names in ([], ["TestUnexecuted"], ["TestMain"]):
            self.change(
                "parser",
                "run",
                stdout=json.dumps(
                    dict(file=self.db.put(self.added) + ".txt", tests=names)
                ),
            )
            self.assertFalse(self.judge()["sensitive"])

    def test_no_false_sensitivity(self):
        old = list(
            stream("orders", dict(TestOld="fail", TestChild="skip", TestNew="pass"))
        )
        actual = list(
            stream("orders", dict(TestOld="pass", TestChild="skip", TestNew="fail"))
        )
        extra = list(stream("orders/util", {}))
        for rows in (
            old,
            actual[:5] + actual[6:],
            actual + actual,
            actual[:-1],
            list(stream("orders", {"TestNew": "fail"})),
            actual + [dict(Action="build-fail", ImportPath="orders/util")],
            [
                dict(Action="start", Package="orders"),
                dict(Action="fail", Package="orders", FailedBuild="orders"),
            ],
        ):
            self.change(
                "fault", "test", stdout="\n".join(map(json.dumps, rows + extra))
            )
            result = self.judge()
            self.assertTrue(result["passed"])
            self.assertFalse(result["sensitive"])
        self.change("fault", "test", exit=0)
        self.assertFalse(self.judge()["sensitive"])

    def test_malformed_events(self):
        for text in (
            '{"Package":"orders","Action":"start","Action":"start"}',
            '["start"]',
            "{",
            "null",
            '{"Action":"pass","Package":[]}',
        ):
            self.change("clean", "test", stdout=text)
            self.assertFalse(self.judge()["passed"])

    def test_skipped_introduced_test(self):
        rows = list(
            stream("orders", dict(TestOld="pass", TestChild="skip", TestNew="skip"))
        )
        rows.extend(stream("orders/util", {}))
        self.change("clean", "test", stdout="\n".join(map(json.dumps, rows)))
        self.assertFalse(self.judge()["passed"])

    def test_infrastructure_incidents(self):
        for updates in (
            dict(reason="output_limit"),
            dict(reason="timeout"),
            dict(image="drift"),
            dict(source=self.base),
            dict(command=[]),
            dict(exit=125),
        ):
            self.change("clean", "test", **updates)
            with self.assertRaises(InfrastructureError):
                self.judge()
            last = self.receipts[-1]
            self.assertEqual(json.loads(self.db.read(fingerprint(last))), last)
        self.change("base", "test", exit=1)
        with self.assertRaises(InfrastructureError):
            self.judge()
        self.change("parser", "run", stdout="invalid")
        with self.assertRaises(InfrastructureError):
            self.judge()
