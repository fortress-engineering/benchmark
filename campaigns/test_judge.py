"""Negative controls for concealed grading. All bytes here are synthetic."""

import json
import unittest
from unittest.mock import patch
from campaigns.judge import answer, within, checks, evaluate, stream, implementation
from campaigns.test_native import Memory
from campaigns.archive import fingerprint
from execution.sandbox import InfrastructureError
from trials.grading import validate_verdict


class Grading(unittest.TestCase):
    def test_strict(self):
        keys = dict(x=[1], y=["a", "b"])
        self.assertTrue(answer('{"y":"b","x":1}', keys))
        for text in [
            "{}",
            '{"y":"a","x":true}',
            '{"y":"a","x":2,"x":1}',
            '{"y":"a","x":1.0}',
            '{"x":1,"y":"a","z":2}',
            "null",
            "NaN",
            "not-json",
        ]:
            self.assertFalse(answer(text, keys), text)

    def test_scope(self):
        before = {
            "orders/main.go": "a",
            "orders/main_test.go": "b",
            "network/wire/server.go": "s",
        }
        clean = before | {"orders/main.go": "c", "orders/add_test.go": "d"}
        self.assertTrue(within(before, clean, "orders"))
        self.assertFalse(within(before, before, "orders"))
        self.assertFalse(within(before, clean | {"orders/main_test.go": "x"}, "orders"))
        self.assertFalse(within(before, clean, "network"))
        self.assertFalse(
            within(before, before | {"network/wire/server.go": "t"}, "network")
        )

    def test_hidden(self):
        db = Memory()
        data = dict(commands=[dict(Op="read")], expected=[dict(test=True)])
        raw = dict(exit=0, reason=None, stdout='{"test":true}\n', stderr="")
        with patch("campaigns.judge.execute", return_value=raw) as worker:
            passed, ref = stream(db, "candidate", "network", data)
            self.assertTrue(passed)
            self.assertEqual(ref, db.save(raw))
            self.assertEqual(worker.call_args.args[4], b'{"Op":"read"}\n')
            raw.update(stdout='{"test":1}\n')
            self.assertFalse(stream(db, "candidate", "network", data)[0])
            raw.update(reason="timeout")
            with self.assertRaises(InfrastructureError):
                stream(db, "candidate", "network", data)

    def test_keys(self):
        from pathlib import Path
        import tempfile

        db = Memory()
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        db.root = Path(temp.name)
        db.replica = db
        source = db.put(b"source")
        config = db.save(dict(schema="trial-config/1", readonly=True, source=source))
        keys = dict(
            primary={"event": ["sent"]},
            hidden={"path": ["action.go"]},
            adverse={"unknown": ["bad"]},
            compatibility={"old": [False]},
        )
        data = dict(schema="task-oracle/1", readonly=True, answers=keys)
        key = db.save(
            dict(
                schema="trial-truth/1",
                checks=checks(data),
                judge=db.save(implementation()),
                oracle=db.save(data),
            )
        )
        authority = db.save(
            dict(schema="trial-release/1", configuration=config, truth=key)
        )
        correct = dict(event="sent", path="action.go", unknown="bad", old=False)
        for obj, want in [
            (correct, True),
            (dict(correct, old=0), False),
            (dict(correct, path="other.go"), False),
        ]:
            candidate = dict(source=source, answer=db.put(json.dumps(obj).encode()))
            reply = evaluate(db, candidate, authority)
            self.assertEqual(reply["candidate"], fingerprint(candidate))
            self.assertIs(reply["accepted"], want)
            validate_verdict(db, authority, candidate, reply)
            with self.assertRaises(ValueError):
                validate_verdict(
                    db, authority, candidate, dict(reply, accepted=not want)
                )
