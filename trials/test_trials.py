"""Only scripted, in-memory provider responses. Optional native run uses a local pinned image."""

import json
import os
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import patch

from campaigns.archive import Archive, fingerprint, identity
from campaigns.population import plan
from campaigns.replica import Replicated
from execution.provider import ProviderError
from execution.subscription import Codex, guard, normalized
from . import GATES, configuration, dispatch, prepare, register, rehearse, verify
from .session import _Subscription, accounting
from .workspace import decode

FINISH = '{"action":"finish","answer":"valid"}'
SUBMIT = '{"action":"submit","answer":"valid"}'
TEST = '{"action":"test"}'
RECOVER = [
    '{"action":"move","path":"go.mod","destination":"held.txt"}',
    TEST,
    '{"action":"move","path":"held.txt","destination":"go.mod"}',
]


def interrupted_worker(db, source, argv, seconds, capacity):
    if argv[2] == "prices":
        raise RuntimeError("second worker stopped")
    return dict(
        source=source,
        command=argv,
        exit=0,
        reason=None,
        stdout="success",
        stderr="",
        image="fixture",
        container="first",
        cpu_ns=1,
        peak_bytes=1,
        wall_ms=1,
    )


def grade(db, candidate):
    accepted = db.read(candidate["answer"]) == b"valid"
    return dict(
        candidate=fingerprint(candidate),
        accepted=accepted,
        evidence=db.save({"pass": accepted}),
    )


def snapshot(db):
    data = {
        "go.mod": "module orders\n\ngo 1.22\n",
        "main.go": "package orders\n\nfunc Price() int { return 1 }\n",
        "prices/go.mod": "module network\n\ngo 1.22\n",
        "prices/rates.go": "package network\n\nconst Tax = 10\n",
        "prices/check/check.go": "package check\n\nconst Floor = 10\n",
        "README.md": "x" * 16010 + "\nFinal line.",
    }
    return db.save(
        dict(
            schema="snapshot/1", files={k: db.put(v.encode()) for k, v in data.items()}
        )
    )


class Trials(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.db = Archive(self.root / "db")
        self.source = snapshot(self.db)
        self.cfg = configuration(self.db, self.source, "Complete the request", 30)

    def run_script(self, actions, cfg=None, evaluate=grade):
        result = rehearse(self.db, cfg or self.cfg, actions, evaluate)
        self.assertEqual(verify(self.db, fingerprint(result)), result)
        return result, self.db.load(result["receipt"], "trial-session/1")

    def test_journal_and_submissions(self):
        result, raw = self.run_script(
            [
                "not JSON",
                '{"action":"read","path":"main.go"}',
                '{"action":"search","text":"Price"}',
                '{"action":"read","path":"README.md","offset":16000}',
                '{"action":"replace","path":"main.go","old":"return 1","text":"return 2"}',
                '{"action":"diff"}',
                SUBMIT,
                '{"action":"move","path":"main.go","destination":"amount.go"}',
                '{"action":"finish","answer":"invalid"}',
            ]
        )
        self.assertTrue(result["valid"] and result["lost"] and raw["synthetic"])
        self.assertFalse(result["accepted"])
        self.assertEqual(result["first_correct_ns"], raw["submissions"][0]["ns"])
        self.assertEqual(raw["timing"]["malformed"], 1)
        self.assertEqual(raw["navigation"]["repeated"], 1)
        self.assertIn("Final line.", raw["transcript"][9]["content"])
        self.assertIn(
            "+func Price() int { return 2 }", raw["transcript"][13]["content"]
        )
        self.assertIn("amount.go", self.db.snapshot(raw["source"]))
        self.assertEqual(raw["events"][-1]["ns"], sum(raw["components_ns"].values()))
        key = raw["journal"]
        steps = []
        while key:
            step = self.db.load(key, "trial-step/1")
            steps.append(step["action"])
            key = step["previous"]
        self.assertEqual(
            steps[::-1],
            [m["content"] for m in raw["transcript"] if m["role"] == "assistant"],
        )

    def test_preflight(self):
        for minutes in (True, 0, 15.0, 16, 61):
            with self.assertRaises(ValueError):
                configuration(self.db, self.source, "Work", minutes)
        with self.assertRaisesRegex(ValueError, "hidden exposure"):
            configuration(
                self.db,
                self.source,
                "Work",
                15,
                hidden=[self.db.snapshot(self.source)["main.go"]],
            )
        for minutes in (15, 30, 60):
            cfg = configuration(self.db, self.source, "Work", minutes, readonly=True)
            _, raw = self.run_script(
                ['{"action":"delete","path":"main.go"}', FINISH], cfg
            )
            self.assertTrue(raw["tools"][0]["error"])
            self.assertEqual(raw["source"], self.source)
            self.assertEqual(raw["timing"]["ceiling_ns"], minutes * 60 * 10**9)
        with self.assertRaises(ValueError):
            self.run_script([FINISH], dict(self.cfg, limits={}))

    def test_replay_detects_substitution(self):
        result, raw = self.run_script([FINISH])
        with self.assertRaisesRegex(ValueError, "grade mismatch"):
            verify(self.db, self.db.save(dict(result, accepted=False)))
        raw["transcript"][2]["content"] = SUBMIT
        with self.assertRaisesRegex(ValueError, "step mismatch"):
            verify(self.db, self.db.save(dict(result, receipt=self.db.save(raw))))

    def test_paths_and_parser(self):
        for invalid in (
            '{"action":"finish","action":"test"}',
            '{"action":"search","text":123}',
            '{"action":"test","command":"echo"}',
            '{"action":"list","offset":true}',
            '{"action":"read","path":"x"}x',
            '{"action":"exec"}',
            "[]",
        ):
            self.assertIsNone(decode(invalid)[1])
        paths = [
            "../x",
            "a//b",
            "c:/tmp",
            "a:stream",
            "\\unc",
            "CON",
            ".git/config",
            "MAIN.GO",
            "MAIN.go/a",
            "Prices/new.go",
        ]
        _, raw = self.run_script(
            [json.dumps(dict(action="write", path=p, text="x")) for p in paths]
            + [FINISH]
        )
        self.assertTrue(all(t.get("error") for t in raw["tools"]))
        self.assertEqual(raw["source"], self.source)

    def test_limit_and_interrupted_request(self):
        result, raw = self.run_script([SUBMIT] * 4)
        self.assertEqual(len(raw["submissions"]), 3)
        self.assertTrue(result["accepted"])
        result, raw = self.run_script([SUBMIT])
        self.assertEqual(raw["status"], "timeout")
        self.assertTrue(raw["incomplete"] and result["accepted"])
        self.assertIsNone(raw["accounting"])
        self.assertEqual(raw["timing"]["turns"][-1]["status"], "outstanding")

    def test_clock_rejects_candidate_at_ceiling(self):
        ns = 0

        def late():
            nonlocal ns
            ns = 30 * 60 * 10**9
            yield FINISH

        with patch("trials.session.time.monotonic_ns", side_effect=lambda: ns):
            result, raw = self.run_script(late())
        self.assertEqual(raw["submissions"], [])
        self.assertFalse(result["accepted"])
        self.assertEqual(raw["status"], "timeout")

    def test_grader_failure_preserves_raw(self):
        result, raw = self.run_script(
            [FINISH], evaluate=lambda db, c: dict(grade(db, c), candidate="forged")
        )
        self.assertFalse(result["valid"])
        self.assertEqual(result["evaluation_error"], "InputError")
        self.assertEqual(raw["status"], "submitted")

    def test_native_mapping(self):
        calls = []

        def fake(db, source, argv, seconds, capacity):
            calls.append(argv)
            return dict(
                exit=0,
                reason=None,
                stdout="success",
                stderr="",
                source=source,
                command=argv,
                image="fixture",
                container=str(len(calls)),
                cpu_ns=1,
                peak_bytes=1,
                wall_ms=1,
            )

        with patch("trials.workspace.execute", fake):
            result, raw = self.run_script(
                [json.dumps(dict(action=x)) for x in ("build", "test", "vet", "format")]
                + [FINISH]
            )
        self.assertTrue(result["valid"])
        self.assertEqual(calls[0], ["go", "-C", ".", "build", "-o", "/dev/null", "."])
        self.assertEqual(
            calls[3], ["go", "-C", "prices", "test", "-count=1", ".", "./check"]
        )
        self.assertEqual(calls[5], ["go", "-C", "prices", "vet", ".", "./check"])
        self.assertEqual(calls[-1], ["gofmt", "-d", "."])
        self.assertEqual(len(raw["processes"]), 7)

    def test_native_input_error_replays_without_worker(self):
        with patch("trials.workspace.execute") as worker:
            result, raw = self.run_script([*RECOVER, FINISH])
        worker.assert_not_called()
        self.assertTrue(result["accepted"])
        self.assertEqual(raw["source"], self.source)
        self.assertEqual(raw["processes"], [])
        self.assertEqual(
            raw["transcript"][5]["content"], "input error: source outside a Go module"
        )
        raw["transcript"][5]["content"] = "unrelated error"
        with self.assertRaisesRegex(ValueError, "native input error mismatch"):
            verify(self.db, self.db.save(dict(result, receipt=self.db.save(raw))))

    def test_interrupted_worker_prefix(self):
        with patch("trials.workspace.execute", interrupted_worker):
            result, raw = self.run_script([SUBMIT, TEST])
        self.assertFalse(result["valid"])
        self.assertEqual(raw["invalid"], "RuntimeError")
        self.assertEqual(len(raw["processes"]), 1)
        step = self.db.load(raw["journal"], "trial-step/1")
        self.assertEqual(step["tool"]["processes"], [0])
        self.assertEqual(step["action"], TEST)
        self.assertIsNone(step["reply"])
        self.assertEqual(raw["transcript"][-1]["role"], "assistant")
        process = raw["processes"][0]
        for changed in (
            [process, process],
            [dict(process, command=["other"])],
            [dict(process, stdout="altered")],
        ):
            receipt = self.db.save(dict(raw, processes=changed))
            with self.assertRaises(ValueError):
                verify(self.db, self.db.save(dict(result, receipt=receipt)))
        with patch("trials.workspace.execute", side_effect=KeyboardInterrupt):
            result, raw = self.run_script([TEST])
        self.assertFalse(result["valid"])
        self.assertEqual(raw["tools"][0]["processes"], [])

    @unittest.skipUnless(
        os.getenv("TRIALS_DOCKER") == "1", "set TRIALS_DOCKER=1 for cold workers"
    )
    def test_docker(self):
        result, raw = self.run_script(
            [json.dumps(dict(action=x)) for x in ("test", "build", "vet", "format")]
            + [FINISH]
        )
        self.assertTrue(result["accepted"], raw["invalid"])
        self.assertEqual(len(raw["processes"]), 7)
        for p in raw["processes"]:
            self.assertEqual((p["exit"], p["reason"]), (0, None), p["stderr"])
            self.assertGreater(p["cpu_ns"], 0)
            self.assertGreater(p["peak_bytes"], 0)

    def test_accounting(self):
        rate = dict(uncached=10, cached=2, writes=4, output=20)
        rows = [
            dict(input=50, cached=20, writes=5, output=10, reasoning=4, tariff=rate)
        ]
        record = accounting(rows, False, False)
        self.assertEqual(record["uncached"], 25)
        self.assertEqual(record["inference_nusd"], 510)
        self.assertIsNone(accounting(rows, False, True)["inference_nusd"])
        self.assertIsNone(accounting(rows, True, False))
        rows[0]["writes"] = None
        self.assertIsNone(accounting(rows, False, False)["inference_nusd"])
        rows[0]["cached"] = 51
        with self.assertRaises(ValueError):
            accounting(rows, False, False)

    def test_observable_catalog_and_interruption(self):
        agent = _Subscription("gpt-6.3-astra", "low", None)
        row = dict(
            model=agent.model, supportedReasoningEfforts=[dict(reasoningEffort="low")]
        )
        agent.service_pin = fingerprint(row)
        agent.meta["included"] = [{}]
        with patch.object(
            agent,
            "rpc",
            side_effect=[dict(data=[], nextCursor="next"), dict(data=[row])],
        ):
            agent.service_check(10**9)
        self.assertEqual(agent.meta["service"], agent.service_pin)
        for data in [
            [],
            [row, row],
            [dict(row, version="new")],
            [dict(row, model="other")],
        ]:
            with (
                patch.object(agent, "rpc", return_value=dict(data=data)),
                self.assertRaises(ProviderError),
            ):
                agent.service_check(10**9)
        for packet, reason in [
            (
                dict(
                    method="error",
                    params=dict(
                        error=dict(codexErrorInfo="rateLimitExceeded"), willRetry=True
                    ),
                ),
                "throttle",
            ),
            (dict(id=1, error=dict(code=429)), "throttle"),
            (
                dict(
                    method="turn/completed",
                    params=dict(
                        turn=dict(
                            status="failed",
                            error=dict(codexErrorInfo="internalServerError"),
                        )
                    ),
                ),
                "interruption",
            ),
        ]:
            agent.events.put(json.dumps(packet))
            with self.assertRaisesRegex(ProviderError, reason):
                agent.receive(10**9)

    def test_provider_guards(self):
        credits = dict(hasCredits=False, unlimited=False, balance="0")
        limits = dict(
            limitId="codex",
            planType="promax",
            spendControlReached=False,
            credits=credits,
            primary=dict(usedPercent=94),
        )
        account = dict(type="chatgpt", planType="promax")
        guard(account, limits)
        for change in (
            dict(credits=dict(credits, balance="1")),
            dict(credits=None),
            dict(primary=dict(usedPercent=95)),
            dict(secondary={}),
            dict(primary=dict(usedPercent=True)),
            dict(spendControlReached=True),
        ):
            with self.assertRaises(ProviderError):
                guard(account, dict(limits, **change))
        with self.assertRaises(ProviderError):
            guard(dict(account, type="apiKey"), limits)
        agent = _Subscription("gpt-6.3-astra", "low", None)
        for event in (
            dict(method="model/rerouted"),
            dict(id=1, method="tools/call"),
            dict(
                method="item/started", params=dict(item=dict(type="commandExecution"))
            ),
        ):
            agent.events.put(json.dumps(event))
            with self.assertRaises(ProviderError):
                agent.receive(10**9)

    def test_direct_entitlement_before_each_request(self):
        limits = dict(
            limitId="codex",
            planType="promax",
            spendControlReached=False,
            primary=dict(
                usedPercent=7, windowDurationMins=60, resetsAt=int(time.time()) + 900
            ),
            credits=dict(hasCredits=False, unlimited=False, balance="0"),
        )
        account = dict(type="chatgpt", planType="promax", email="private")
        good = dict(
            rateLimits=limits,
            rateLimitsByLimitId=dict(codex=limits),
            ordinaryUsageAllowed=True,
            accountId="private",
        )
        for bad in [
            dict(good, ordinaryUsageAllowed=v) for v in (None, False, 1, "true")
        ] + [
            {k: v for k, v in good.items() if k != "ordinaryUsageAllowed"},
            dict(good, rateLimitsByLimitId={}),
            dict(
                good,
                rateLimitsByLimitId=dict(codex=dict(limits, spendControlReached=True)),
            ),
        ]:
            agent = _Subscription("gpt-6.3-astra", "low", None)
            with patch.object(
                agent,
                "rpc",
                side_effect=[dict(account=account), good, dict(account=account), bad],
            ) as rpc:
                agent.check(10**9)
                agent.check_limits(limits)
                with self.assertRaises(ProviderError):
                    agent.next([dict(content="test")], None, 1)
                self.assertEqual(
                    [c.args[0] for c in rpc.call_args_list],
                    ["account/read", "account/rateLimits/read"] * 2,
                )
                self.assertEqual(
                    rpc.call_args_list[-1].args[1], dict(supportsLunaReserve=False)
                )
                self.assertEqual([s["index"] for s in agent.meta["included"]], [0, 2])
                self.assertNotIn("private", str(agent.meta))

    def test_replay_requires_separate_capacity_reads(self):
        from .verify import access
        from copy import deepcopy

        agent = _Subscription("gpt-6.3-astra", "low", None)
        scripted_access(agent)
        agent.meta["thread"] = "fixture"
        agent.meta["limits"].append(agent.meta["limits"][-1])
        raw = dict(
            invalid=False,
            metadata=agent.meta,
            events=[dict(event="request_sent", capacity=1)],
        )
        conditions = dict(
            service_identity="a" * 64,
            model=agent.model,
            reasoning="low",
            service="default",
            image="fixture",
        )
        access(raw, conditions)
        for field, value in (
            ("index", 0),
            ("allowed", False),
            ("allowed", 1),
            ("consistent", None),
            ("service", "d" * 64),
        ):
            changed = deepcopy(raw)
            changed["metadata"]["included"][1][field] = value
            with self.assertRaises(ValueError):
                access(changed, conditions)
        for index in [0, 2, True]:
            changed = dict(raw, events=[dict(event="request_sent", capacity=index)])
            with self.assertRaises(ValueError):
                access(changed, conditions)
        raw["events"] *= 2
        with self.assertRaises(ValueError):
            access(raw, conditions)

    def test_subscription_protocol_fixture(self):
        agent = _Subscription("gpt-6.3-astra", "low", None)
        agent.meta["thread"] = "fixture"
        events = []
        agent.mark = lambda name, **kw: events.append(name)
        account = dict(type="chatgpt", planType="promax", email="private")
        limits = dict(
            limitId="codex",
            planType="promax",
            spendControlReached=False,
            credits=dict(hasCredits=False, unlimited=False, balance="0"),
            primary=dict(
                usedPercent=94, windowDurationMins=60, resetsAt=int(time.time()) + 900
            ),
        )
        packets = [
            dict(id=1, result=dict(account=account)),
            dict(
                id=2,
                result=dict(
                    rateLimits=limits,
                    rateLimitsByLimitId=dict(codex=limits),
                    ordinaryUsageAllowed=True,
                ),
            ),
            dict(id=3, result=dict(turn=dict(id="turn"))),
            dict(
                method="item/completed",
                params=dict(item=dict(type="reasoning", text="private")),
            ),
            dict(method="item/agentMessage/delta", params=dict(delta=FINISH)),
            dict(
                method="item/completed",
                params=dict(item=dict(type="agentMessage", text=FINISH)),
            ),
            dict(
                method="thread/tokenUsage/updated",
                params=dict(
                    turnId="turn",
                    tokenUsage=dict(total=dict(inputTokens=35, outputTokens=7)),
                ),
            ),
            dict(
                method="turn/completed",
                params=dict(turn=dict(id="turn", status="completed")),
            ),
            dict(
                method="account/rateLimits/updated",
                params=dict(rateLimits=dict(limits, primary=dict(usedPercent=95))),
            ),
        ]
        after = packets.pop()
        for packet in packets:
            if "method" in packet and packet["method"] != "account/rateLimits/updated":
                p = packet["params"]
                p.update(threadId="fixture", turnId="turn")
                if "delta" in p:
                    p["itemId"] = "visible"
                if "item" in p:
                    p["item"]["id"] = "visible"

        def send(id, **kw):
            for packet in packets[id - 1 : id] if id < 3 else packets[2:]:
                agent.events.put(json.dumps(packet))

        with patch.object(agent, "send", send), patch.object(agent, "service_check"):
            self.assertEqual(agent.next([dict(content="test")], None, 1), FINISH)
        self.assertEqual(events, ["request_sent", "request_accepted", "first_visible"])
        self.assertNotIn("private", str((agent.log, agent.meta, agent.requests)))
        agent.events.put(json.dumps(after))
        with self.assertRaisesRegex(ProviderError, "reserve"):
            agent.receive(10**9)

    def test_replay_rejects_inconsistent_raw(self):
        result, raw = self.run_script(['{"action":"list"}', FINISH])
        for change in [
            dict(status="invalid"),
            dict(processes=[dict(arbitrary=True)]),
            dict(
                transcript=[
                    dict(
                        role="developer",
                        content="x" * len(raw["transcript"][0]["content"]),
                    ),
                    *raw["transcript"][1:],
                ]
            ),
            dict(
                transcript=raw["transcript"] + [dict(role="assistant", content=FINISH)]
            ),
            dict(incomplete=True),
        ]:
            with self.assertRaises(ValueError):
                verify(
                    self.db,
                    self.db.save(
                        dict(result, receipt=self.db.save(dict(raw, **change)))
                    ),
                )

    def test_foreign_output(self):
        for method, params in [
            (
                "item/completed",
                dict(
                    turnId="other", item=dict(type="agentMessage", text=FINISH, id="m")
                ),
            ),
            ("item/agentMessage/delta", dict(turnId="other", delta=FINISH, itemId="m")),
            (
                "item/completed",
                dict(
                    turnId="turn",
                    item=dict(type="agentMessage", text=FINISH, id="other"),
                ),
            ),
            ("thread/tokenUsage/updated", dict(turnId="other")),
            ("turn/completed", dict(turn=dict(id="other"))),
        ]:
            agent = _Subscription("gpt-6.3-astra", "low", None)
            agent.meta["thread"] = "fixture"
            agent.mark = lambda *a, **kw: None
            scripted_access(agent)
            responses = [
                dict(id=1, result=dict(turn=dict(id="turn"))),
                dict(
                    method="item/agentMessage/delta",
                    params=dict(
                        threadId="fixture", turnId="turn", delta="x", itemId="m"
                    ),
                ),
                dict(method=method, params=dict(threadId="fixture", **params)),
            ]

            def send(**kw):
                for p in responses:
                    agent.events.put(json.dumps(p))

            with (
                patch.object(agent, "check", return_value=0),
                patch.object(agent, "service_check"),
                patch.object(agent, "send", send),
                self.assertRaises(ProviderError),
            ):
                agent.next([dict(content="test")], None, 1)
            self.assertEqual(agent.partial, ["x"])
            self.assertEqual(agent.requests, [])


def judge(db, candidate, authority):
    key = db.load(authority, "trial-release/1")["truth"]
    truth = db.load(key, "trial-truth/1")
    binding = dict(authority=authority, truth=key, candidate=fingerprint(candidate))
    checks = {
        group: {
            name: db.save(
                dict(
                    schema="trial-check/1",
                    group=group,
                    name=name,
                    passed=True,
                    artifact=db.save([group, name, candidate]),
                    **binding,
                )
            )
            for name in names
        }
        for group, names in truth["checks"].items()
    }
    return dict(
        candidate=fingerprint(candidate),
        accepted=True,
        evidence=db.save(dict(schema="trial-grade/1", checks=checks, **binding)),
    )


judge.judge = identity(b"fixture judge")


def scripted_access(agent):
    agent.meta.update(
        service="a" * 64,
        ephemeral=True,
        account=dict(type="chatgpt", planType="promax"),
        isolation=dict(
            model=agent.model,
            modelProvider="openai",
            isolatedDynamicTools=True,
            instructionSources=[],
            reasoningEffort="low",
            serviceTier="default",
            sandbox=dict(type="readOnly", networkAccess=False),
        ),
    )
    agent.meta["limits"].append(
        dict(
            planType="promax",
            limitId="codex",
            spendControlReached=False,
            primary=dict(
                usedPercent=10, windowDurationMins=60, resetsAt=int(time.time()) + 900
            ),
            credits=dict(hasCredits=False, unlimited=False, balance="0"),
        )
    )

    if not agent.meta["included"]:
        agent.meta["included"].append(
            dict(index=0, service="a" * 64, allowed=True, consistent=True)
        )
        agent.meta["limits"].append(agent.meta["limits"][0])
    agent.meta["included"].append(
        dict(
            index=len(agent.meta["limits"]) - 1,
            service="a" * 64,
            allowed=True,
            consistent=True,
        )
    )


def finished(agent, *args):
    scripted_access(agent)
    agent.meta["thread"] = "thread"
    agent.mark("request_sent", capacity=agent.meta["included"][-1]["index"])
    agent.meta.setdefault("start_order", []).append(
        dict(frames=[], reply=identity("abc".encode()))
    )
    agent.mark("request_accepted", thread="thread", turn="abc")
    raw, row = normalized(
        dict(inputTokens=30, cachedInputTokens=10, outputTokens=10),
        {},
        "abc",
        agent.model,
        None,
    )
    raw.update(thread="thread", item="m1", action=identity(FINISH.encode()))
    agent.requests.append(row)
    agent.log.append(raw)
    return FINISH


def scripted_turn(agent, actions, thread):
    scripted_access(agent)
    i = len(agent.requests)
    turn = f"{thread}/{i}"
    text = actions[i]
    agent.meta["thread"] = thread
    agent.mark("request_sent", capacity=agent.meta["included"][-1]["index"])
    agent.meta.setdefault("start_order", []).append(
        dict(frames=[], reply=identity(turn.encode()))
    )
    agent.mark("request_accepted", thread=thread, turn=turn)
    raw, row = normalized(
        dict(
            inputTokens=30 * (i + 1),
            outputTokens=10 * (i + 1),
            cachedInputTokens=0,
            reasoningOutputTokens=0,
        ),
        agent.log[-1]["total"] if agent.log else {},
        turn,
        agent.model,
        None,
    )
    raw.update(thread=thread, item=f"m{i}", action=identity(text.encode()))
    agent.requests.append(row)
    agent.log.append(raw)
    return text


TURN_LOOP = Codex.next


class Releases(unittest.TestCase):
    """Replace only the physical-disk check, client lookup and provider I/O."""

    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        root = Path(directory.name)
        self.db = Replicated.__new__(Replicated)
        Archive.__init__(self.db, root / "primary")
        self.db.replica = Archive(root / "mirror")
        self.hidden = [self.db.put(b"fixture judge"), self.db.put(b"oracle")]
        self.config = configuration(
            self.db, snapshot(self.db), "Complete the request", 30, hidden=self.hidden
        )
        self.study = self.db.save(plan("a" * 64))
        # Exercise the trial primitive independently from wave sequencing.
        # campaigns.test_study covers the unmocked scheduler.
        env = patch.dict(os.environ, BENCHMARK_SERVICE="a" * 64)
        env.start()
        self.addCleanup(env.stop)
        self.start_patch("campaigns.study.eligible", return_value=True)
        self.start_patch("trials.release.client_id", return_value="c" * 64)
        self.open = self.start_patch(
            "execution.subscription.Codex.open", return_value=None
        )
        self.start_patch("execution.subscription.Codex.next", return_value=FINISH)
        self.start_patch(
            "subprocess.Popen", side_effect=AssertionError("no subprocess")
        )

    def start_patch(self, name, **kwargs):
        hook = patch(name, **kwargs)
        self.addCleanup(hook.stop)
        return hook.start()

    def register(self, neutral=False, cfg=None, slot=None):
        db = self.db
        cfg = cfg or self.config
        if not slot:
            slot = (
                "C/maintenance/feature/1"
                if cfg["predecessor"]
                else "B/feature/anchor/1"
            ) + "/small/clean"
        self.truth = db.save(
            dict(
                schema="trial-truth/1",
                study=self.study,
                slot=slot,
                configuration=fingerprint(cfg),
                judge=judge.judge,
                task=db.put(b"task"),
                oracle=self.hidden[1],
                protocol=db.put(b"protocol"),
                checks={
                    group: [group]
                    for group in (
                        "primary",
                        "hidden",
                        "native",
                        "adverse",
                        "compatibility",
                    )
                },
            )
        )
        db.pin("seal", self.truth, self.truth)
        configs = [cfg]
        study = self.study
        if neutral:
            guard = db.put(b"guard")
            rubric = db.save(
                dict(
                    schema="neutral-truth/1",
                    guard=guard,
                    criteria="criteria",
                    answers=["answer"],
                )
            )
            configs = [
                configuration(
                    db,
                    cfg["source"],
                    "exercise",
                    n,
                    readonly=n == 15,
                    hidden=[guard, rubric],
                )
                for n in (15, 30)
            ]
            self.config = configs[0]
            study = db.save(
                dict(
                    schema="neutral-pair/1",
                    source=cfg["source"],
                    rubric=rubric,
                    configs=list(map(fingerprint, configs)),
                )
            )
        key = register(
            db,
            configs,
            study=study,
            operator="operator",
            reviewer="reviewer",
            neutral=neutral,
            slots=None if neutral else [slot],
            truths=None if neutral else [self.truth],
        )
        db.pin("seal", key, key)
        r = db.load(key, "trial-registration/1")
        gates = {
            gate: db.save(
                dict(
                    schema="trial-gate/1",
                    gate=gate,
                    registration=key,
                    passed=True,
                    owner="reviewer",
                    client=r["client"],
                    conditions=fingerprint(r["conditions"]),
                    tariff=fingerprint(None),
                    evidence=db.put(gate.encode()),
                )
            )
            for gate in GATES
        }
        if neutral:
            method = db.save(
                dict(
                    schema="neutral-method/1",
                    registration=key,
                    files={"test": db.put(b"test")},
                )
            )
            db.pin("seal", fingerprint([key, "method"]), method)
            del gates["calibration"]
        return key, gates

    def test_release_binding(self):
        db = self.db
        key, gates = self.register()
        with self.assertRaises(ValueError):
            prepare(db, key, 0, dict(self.config, minutes=15), gates)
        with self.assertRaises(ValueError):
            prepare(db, key, 0, self.config, dict(gates, consent=gates["custody"]))
        with self.assertRaises(ValueError):
            prepare(
                db,
                key,
                0,
                self.config,
                {k: v for k, v in gates.items() if k != "calibration"},
            )
        authority = prepare(db, key, 0, self.config, gates)
        with (
            patch("trials.release.client_id", return_value="d" * 64),
            self.assertRaises(ValueError),
        ):
            dispatch(db, authority, judge)
        db.replica.pin("correction", key, self.study)
        with self.assertRaises(ValueError):
            dispatch(db, authority, judge)
        self.open.assert_not_called()

    def test_neutral_outage(self):
        db = self.db
        key, gates = self.register(neutral=True)
        authority = prepare(db, key, 0, self.config, gates)
        self.open.side_effect = ProviderError("reserve reached")
        result = dispatch(db, authority)
        self.assertFalse(result["valid"])
        self.assertEqual(verify(db, fingerprint(result)), result)
        self.assertEqual(
            db.load(result["receipt"], "trial-session/1")["invalid"], "ProviderError"
        )
        with self.assertRaisesRegex(ValueError, "already dispatched"):
            dispatch(db, authority)

    def test_slot_and_fork(self):
        from .grading import validate_verdict

        db = self.db
        key, gates = self.register()
        authority = prepare(db, key, 0, self.config, gates)

        gate = gates["truth_release"]
        for callback in (None, grade):
            with self.assertRaisesRegex(ValueError, "registered judge"):
                dispatch(db, authority, callback)
        self.open.assert_not_called()
        with patch.object(Codex, "next", finished):
            result = dispatch(db, authority, judge)
        self.assertTrue(result["accepted"])
        self.assertEqual(db.lookup("receipt", authority), fingerprint(result))
        self.assertEqual(db.replica.lookup("receipt", authority), fingerprint(result))
        candidate = db.load(result["receipt"], "trial-session/1")["submissions"][0]
        verdict = result["judgments"][0]
        evidence = db.load(verdict["evidence"], "trial-grade/1")
        with self.assertRaisesRegex(ValueError, "inconsistent verdict"):
            validate_verdict(db, authority, candidate, dict(verdict, accepted=False))
        for change in (
            dict(truth=self.study),
            dict(checks=dict(evidence["checks"], hidden={})),
            dict(checks=dict(evidence["checks"], native=evidence["checks"]["primary"])),
        ):
            forged = dict(verdict, evidence=db.save(dict(evidence, **change)))
            with self.assertRaises(ValueError):
                validate_verdict(db, authority, candidate, forged)
        with self.assertRaises(ValueError):
            dispatch(db, authority, judge)
        fork = configuration(
            db,
            self.config["source"],
            "Maintain",
            30,
            predecessor=authority,
            hidden=self.hidden,
        )
        key, gates = self.register(cfg=fork)
        child = prepare(db, key, 0, fork, gates)
        child_key, child_gates = key, gates
        files = db.snapshot(fork["source"])
        files["readme.txt"] = db.put(b"different")
        other = db.save(dict(schema="snapshot/1", files=files))
        bad = configuration(
            db, other, "Maintain", 30, predecessor=authority, hidden=self.hidden
        )
        key, gates = self.register(cfg=bad)
        with self.assertRaisesRegex(ValueError, "predecessor"):
            prepare(db, key, 0, bad, gates)
        db.replica.pin("correction", gate, self.study)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            dispatch(db, child, judge)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            prepare(db, child_key, 0, fork, child_gates)

    def test_unrelated_grade(self):
        db = self.db
        key, gates = self.register()
        authority = prepare(db, key, 0, self.config, gates)

        def foreign(db, candidate, authority):
            return dict(
                candidate=fingerprint(candidate),
                accepted=True,
                evidence=db.put(b"foreign"),
            )

        foreign.judge = judge.judge
        with patch.object(Codex, "next", finished):
            result = dispatch(db, authority, foreign)
        self.assertFalse(result["valid"] or result["accepted"] or result["graded"])
        verify(db, fingerprint(result))

    def test_overrun_measurement_checkpoint(self):
        from measurements.measure import coverage, measure, replay
        from measurements.enrollment import session_events

        db = self.db
        positions = db.load(self.study, "balanced-design/1")["order"][:4]
        slot = positions[0]
        unit = slot["id"]
        cfg = configuration(
            db,
            self.config["source"],
            "Onboarding",
            15,
            readonly=True,
            hidden=self.hidden,
        )
        key, gates = self.register(cfg=cfg, slot=unit)
        authority = prepare(db, key, 0, cfg, gates)
        truth = db.save(
            dict(
                schema="measurement-truth/1",
                unit=unit,
                objective="E03",
                truth=dict(limit_seconds=900),
                source=self.truth,
            )
        )
        binding = dict(study=self.study, stage="A", scope="onboarding")
        spec = dict(
            schema="measurement-plan/1",
            objective="E03",
            mode="competitor",
            units={unit: truth},
            definition=coverage()["E03"]["definition"],
            authors=["owner"],
            reviewers=["b", "c"],
            arm=slot["arm"],
            scale=slot["scale"],
            cell="monitor",
            protocol=db.put(b"protocol"),
            **binding,
        )
        plan_key = db.save(spec)
        db.pin("seal", plan_key, plan_key)
        ns = 0

        def timeout(agent, *args):
            nonlocal ns
            if not agent.requests:
                finished(agent)
                agent.log[-1]["action"] = identity(SUBMIT.encode())
                return SUBMIT
            scripted_access(agent)
            agent.mark("request_sent", capacity=agent.meta["included"][-1]["index"])
            agent.meta.setdefault("start_order", []).append(
                dict(frames=[], reply=identity("next".encode()))
            )
            agent.mark("request_accepted", thread="thread", turn="next")
            ns = 900_000_001_000
            raise TimeoutError()

        with (
            patch.object(Codex, "next", timeout),
            patch("trials.session.time.monotonic_ns", side_effect=lambda: ns),
        ):
            result = dispatch(db, authority, judge)
        raw = db.load(result["receipt"], "trial-session/1")
        events = session_events(raw, result)
        # Include both native replay paths in the same checkpoint. An incident
        # in another cell must stay visible without erasing the observed cell.
        recovered_id, incident_id = positions[1]["id"], positions[2]["id"]
        writable = dict(cfg, readonly=False)
        key, gates = self.register(cfg=writable, slot=recovered_id)
        recovery = prepare(db, key, 0, writable, gates)
        with (
            patch.object(
                Codex,
                "next",
                lambda agent, *args: scripted_turn(
                    agent, [*RECOVER, FINISH], "recovered"
                ),
            ),
            patch("trials.workspace.execute") as worker,
        ):
            recovered = dispatch(db, recovery, judge)
        worker.assert_not_called()
        self.assertTrue(recovered["accepted"])
        key, gates = self.register(cfg=writable, slot=incident_id)
        failed = prepare(db, key, 0, writable, gates)
        with (
            patch.object(
                Codex,
                "next",
                lambda agent, *args: scripted_turn(agent, [TEST], "incident"),
            ),
            patch("trials.workspace.execute", interrupted_worker),
        ):
            incident = dispatch(db, failed, judge)
        self.assertFalse(incident["valid"])
        close = db.save(
            dict(
                schema="measurement-close/1",
                **binding,
                sources={
                    unit: fingerprint(result),
                    recovered_id: fingerprint(recovered),
                    incident_id: fingerprint(incident),
                    positions[3]["id"]: None,
                },
            )
        )
        db.pin("seal", fingerprint([self.study, "A", "onboarding"]), close)

        def panel(events, sheet="first"):
            row = dict(
                schema="measurement-record/1",
                source=fingerprint(result),
                unit=unit,
                status="valid",
                events=events,
                plan=plan_key,
            )
            reviews = {
                k: db.save(
                    dict(
                        schema="measurement-review/1",
                        reviewer=k,
                        payload=fingerprint(row),
                        source=db.save([k, sheet]),
                    )
                )
                for k in spec["reviewers"]
            }
            return measure(db, plan_key, {unit: db.save(dict(row, reviews=reviews))})

        # The handcrafted ledger deliberately lacks scheduled controls.
        with self.assertRaises(FileNotFoundError):
            panel(events)
        self.start_patch(
            "campaigns.study.reconcile",
            return_value=db.load(close, "measurement-close/1"),
        )
        cell = panel(events)
        self.assertEqual(replay(db, cell["source"]), cell)
        self.assertTrue(cell["blocked"])
        self.assertEqual(cell["known"], dict(accepted=1, elapsed_seconds=900))
        entry = cell["enrollment"]["ledger"][unit]
        self.assertEqual((entry["elapsed_ns"], entry["overrun_ns"]), (ns, 1000))
        ledger = cell["enrollment"]["ledger"]
        self.assertEqual(ledger[recovered_id]["status"], "accepted")
        self.assertEqual(ledger[incident_id]["status"], "invalid")
        self.assertGreater(ledger[incident_id]["invalid_overhead_ns"], 0)
        with self.assertRaisesRegex(ValueError, "trial event mismatch"):
            panel(dict(events, submissions=[]))
        wrong = db.save(dict(spec, arm=positions[1]["arm"]))
        db.pin("seal", wrong, wrong)
        with self.assertRaisesRegex(ValueError, "foreign cell"):
            measure(db, wrong, {unit: None})

        def review_for(source):
            ref = db.load(source, "measurement-input/1")["observations"][unit]
            return db.load(ref, "measurement-record/1")["reviews"]["b"]

        db.replica.pin("correction", review_for(cell["source"]), self.study)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            replay(db, cell["source"])
        other = panel(events, "second")["source"]
        sheet = db.load(review_for(other), "measurement-review/1")["source"]
        # Pin on just the primary by directly opening that temporary archive.
        primary = Archive(db.root)
        primary.pin("correction", sheet, self.study)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            replay(db, other)
        other = panel(events, "third")["source"]
        ref = db.load(other, "measurement-input/1")["observations"][unit]
        db.replica.pin("correction", ref, self.study)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            replay(db, other)
        other = panel(events, "fourth")["source"]
        primary.pin("correction", truth, self.study)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            replay(db, other)

    def test_blocked_chain_disposition(self):
        from measurements.enrollment import reconcile

        db = self.db
        key, gates = self.register()
        authority = prepare(db, key, 0, self.config, gates)
        self.open.side_effect = ProviderError("app-server stopped")
        dispatch(db, authority, judge)
        self.open.side_effect = None
        slot = "C/author/brief/1/small/clean"
        cfg = configuration(db, self.config["source"], "Brief", 15, hidden=self.hidden)
        key, gates = self.register(cfg=cfg, slot=slot)
        author = prepare(db, key, 0, cfg, gates)
        with patch.object(Codex, "next", finished):
            result = dispatch(db, author, judge)
        review = db.save(
            dict(
                schema="trial-card/1",
                result=fingerprint(result),
                reviewer="reviewer",
                usable=False,
                evidence=db.put(b"card review"),
            )
        )
        db.pin("seal", fingerprint([author, "card"]), review)
        binding = dict(study=self.study, stage="C", scope="stage")
        positions = [
            s
            for s in db.load(self.study, "balanced-design/1")["order"]
            if s["stage"] == "C"
        ]
        close = db.save(
            dict(
                schema="measurement-close/1",
                **binding,
                sources={
                    s["id"]: fingerprint(result) if s["id"] == slot else None
                    for s in positions
                },
            )
        )
        db.pin("seal", fingerprint([self.study, "C", "stage"]), close)
        spec = dict(
            schema="measurement-plan/1",
            **binding,
            arm="clean",
            scale="small",
            units={
                s["id"]: self.truth
                for s in positions
                if s["arm"] == "clean" and s["scale"] == "small"
            },
        )
        key = db.save(spec)
        db.pin("seal", key, key)
        with self.assertRaises((ValueError, FileNotFoundError)):
            reconcile(db, key, spec)
        with patch(
            "campaigns.study.reconcile",
            return_value=db.load(close, "measurement-close/1"),
        ):
            report, _, _ = reconcile(db, key, spec)
        ledger = report["ledger"]
        self.assertEqual(
            ledger["C/maintenance/feature/1/small/clean"]["status"], "blocked-parent"
        )
        self.assertEqual(
            ledger["C/handoff/feature/1/small/clean"]["status"], "blocked-parent"
        )
        self.assertEqual(
            ledger["C/onboard/with/1/small/clean"]["status"], "blocked-card"
        )
        self.assertEqual(report["chains"]["maintenance"]["assigned"], 2)
        self.assertTrue(report["blocked"])
        self.assertIsNone(report["chains"]["maintenance"]["unconditional"])

    def exercise_confirmation(
        self, allowed, ambiguous=False, phases=None, ordering=None
    ):
        """Run the real turn loop against a local, event-driven transport."""
        from measurements.interference import assess
        from .release import approved

        db = self.db
        key, gates = self.register(neutral=True)
        reading = prepare(db, key, 0, self.config, gates)
        registration = db.load(key, "trial-registration/1")
        editing = prepare(
            db, key, 1, db.load(registration["configs"][1], "trial-config/1"), gates
        )
        calls = []

        def setup(agent, instructions):
            scripted_access(agent)
            agent.meta["thread"] = "fixture"
            agent.meta["limits"].pop()
            agent.meta["included"].pop()
            limits = agent.meta["limits"][0]
            agent.service_check = lambda deadline: agent.meta["included"][-1].update(
                service="a" * 64
            )

            def put(**packet):
                agent.events.put(json.dumps(packet))

            def send(id, method, params):
                calls.append(method)
                turn_number = calls.count("turn/start")
                if method == "account/read":
                    put(id=id, result=dict(account=agent.meta["account"]))
                elif method == "account/rateLimits/read":
                    fresh = calls.count(method)
                    put(
                        id=id,
                        result=dict(
                            ordinaryUsageAllowed=allowed if fresh == 2 else True,
                            rateLimits=limits,
                            rateLimitsByLimitId=dict(codex=limits),
                        ),
                    )
                elif method == "turn/start":
                    turn = f"turn-{turn_number}"
                    item = f"item-{turn_number}"
                    text = [
                        '{"action":"list"}',
                        json.dumps(dict(action="finish", answer='["answer"]')),
                    ][turn_number - 1]
                    if ordering:
                        for n in range(9 if ordering == "overflow" else 2):
                            early = dict(
                                threadId="fixture",
                                turnId="different" if ordering == "mismatch" else turn,
                                item=dict(
                                    type="agentMessage"
                                    if ordering == "visible"
                                    else ("userMessage" if not n else "reasoning"),
                                    id="test",
                                    text="never-retain-packet",
                                ),
                            )
                            put(method="item/started", params=early)
                    put(
                        id=id,
                        result=dict(
                            turn=dict(id=None if ordering == "invalid_id" else turn)
                        ),
                    )
                    if ordering in ("mismatch", "overflow", "visible", "invalid_id"):
                        return

                    def event(kind, **values):
                        put(
                            method=kind,
                            params=dict(threadId="fixture", turnId=turn, **values),
                        )

                    if phases:
                        commentary = dict(
                            type="agentMessage", id="note-" + turn, phase="commentary"
                        )
                        note = (
                            '{"action":"test"}'
                            if phases == "different_actions"
                            else text + " "
                        )
                        if phases == "reverse":
                            commentary["phase"] = "final_answer"
                        event("item/started", item=commentary)
                        for fragment in (note[:4], note[4:]):
                            event(
                                "item/agentMessage/delta",
                                itemId=commentary["id"],
                                delta=fragment,
                            )
                        label = {"changed": "final_answer", "omitted": None}.get(
                            phases, "commentary"
                        )
                        event(
                            "item/completed",
                            item=dict(commentary, text=note, phase=label),
                        )
                        if phases in ("changed", "omitted", "reverse"):
                            return
                        if phases in (
                            "chain",
                            "overflow",
                            "chain_conflict",
                            "chain_missing",
                        ):
                            for n in range(7 if phases == "overflow" else 6):
                                packet = dict(commentary, id=commentary["id"] + str(n))
                                fragment = (
                                    note
                                    if phases != "chain_conflict"
                                    else '{"action":"test"}'
                                )
                                event("item/started", item=packet)
                                if n == 6:
                                    put(id="unrejected-overflow")
                                    return
                                event(
                                    "item/agentMessage/delta",
                                    itemId=packet["id"],
                                    delta=fragment,
                                )
                                event(
                                    "item/completed", item=dict(packet, text=fragment)
                                )
                                if phases == "chain_conflict":
                                    return
                        if phases in ("missing_terminal", "chain_missing"):
                            event(
                                "turn/completed", turn=dict(id=turn, status="completed")
                            )
                            return
                        event(
                            "item/started",
                            item=dict(
                                type="agentMessage", id=item, phase="final_answer"
                            ),
                        )
                    if phases == "empty_delta":
                        event("item/agentMessage/delta", itemId=item, delta=False)
                        return
                    if phases == "unbound_terminal":
                        event(
                            "item/completed",
                            item=dict(
                                type="agentMessage",
                                id=item,
                                text=text,
                                phase="final_answer",
                            ),
                        )
                        return
                    event("item/agentMessage/delta", itemId=item, delta=text)
                    if phases == "interrupted":
                        put(id="unexpected")
                        return
                    if ambiguous:
                        event(
                            "item/completed",
                            item=dict(type="agentMessage", id=item, text=text + " "),
                        )
                        return
                    put(
                        method="account/rateLimits/updated",
                        params=dict(rateLimits=dict(limits, spendControlReached=None)),
                    )
                    event(
                        "item/completed",
                        item=dict(
                            type="agentMessage",
                            id=item,
                            text=text,
                            phase="final_answer" if phases else None,
                        ),
                    )
                    if phases == "extra_item":
                        event(
                            "item/started",
                            item=dict(
                                type="agentMessage", id="third", phase="final_answer"
                            ),
                        )
                        return
                    event(
                        "thread/tokenUsage/updated",
                        tokenUsage=dict(
                            total=dict(
                                inputTokens=50 * turn_number,
                                outputTokens=8 * turn_number,
                                cachedInputTokens=0,
                                reasoningOutputTokens=0,
                            )
                        ),
                    )
                    event("turn/completed", turn=dict(id=turn, status="completed"))
                else:
                    self.fail(method)

            agent.send = send

        with patch.object(Codex, "open", setup), patch.object(Codex, "next", TURN_LOOP):
            outcome = dispatch(db, reading)
        self.assertEqual(outcome, verify(db, fingerprint(outcome)))
        raw = db.load(outcome["receipt"], "trial-session/1")
        if ordering:
            from copy import deepcopy
            from .verify import _start_order

            rows = raw["metadata"]["start_order"]
            self.assertNotIn("never-retain-packet", json.dumps(raw))
            if ordering != "valid":
                self.assertFalse(outcome["valid"])
                self.assertFalse(raw["tools"] or raw["usage"])
                self.assertEqual(
                    raw["metadata"]["failure"],
                    "invalid turn id"
                    if ordering == "invalid_id"
                    else "early turn mismatch"
                    if ordering == "mismatch"
                    else "unexpected turn event",
                )
                return
            self.assertEqual(len(rows), 2)
            self.assertEqual(len(rows[0]["frames"]), 2)
            for field, value in (
                ("thread", "a" * 64),
                ("turn", "a" * 64),
                ("kind", "agentMessage"),
                ("ns", 10**18),
                ("has_id", True),
                ("method", "turn/completed"),
            ):
                bad = deepcopy(raw)
                bad["metadata"]["start_order"][0]["frames"][0][field] = value
                with self.assertRaises(ValueError):
                    _start_order(bad, registration)
            with self.assertRaises(ValueError):
                _start_order(raw, dict(conditions={}))
        if phases == "overflow":
            self.assertFalse(outcome["valid"])
            self.assertEqual(
                raw["metadata"]["message_incident"]["reason"], "different_id"
            )
            self.assertFalse(raw["tools"] or raw["usage"])
            return
        if phases == "chain_conflict":
            phases = "different_actions"
        if phases == "chain_missing":
            self.assertFalse(outcome["valid"])
            self.assertEqual(
                raw["metadata"]["phase_error"]["reason"], "missing_terminal"
            )
            self.assertFalse(raw["tools"] or raw["usage"])
            return
        if phases in ("extra_item", "empty_delta"):
            self.assertFalse(outcome["valid"])
            self.assertFalse(raw["tools"] or raw["usage"])
            if phases == "extra_item":
                self.assertEqual(
                    raw["metadata"]["message_incident"]["reason"], "different_id"
                )
            else:
                self.assertEqual(raw["metadata"]["failure"], "unexpected text event")
                self.assertFalse(raw["partial_response"])
            return
        if phases == "interrupted":
            self.assertFalse(outcome["valid"])
            self.assertEqual(
                [f["kind"] for f in raw["metadata"]["commentary"]["turn-1"]["answer"]],
                ["start", "delta"],
            )
            self.assertTrue(raw["partial_response"])
            self.assertFalse(raw["tools"] or raw["usage"])
            return
        if phases in ("changed", "omitted", "reverse"):
            phases = "phase_changed"
        if phases in (
            "different_actions",
            "missing_terminal",
            "phase_changed",
            "unbound_terminal",
        ):
            from .verify import _message_incident
            from copy import deepcopy

            for field, value in (
                ("reason", "unexpected"),
                ("completion", "tampered"),
                ("frames", [{"x": 1}]),
            ):
                altered = deepcopy(raw)
                altered["metadata"]["phase_error"][field] = value
                with self.assertRaises((ValueError, KeyError)):
                    _message_incident(altered, registration["conditions"])
            if phases == "missing_terminal":
                altered = deepcopy(raw)
                altered["metadata"]["phase_error"]["reason"] = "different_actions"
                with self.assertRaises(ValueError):
                    _message_incident(altered, registration["conditions"])
                meta = altered["metadata"]
                failure = meta.pop("phase_error")
                frames = failure["frames"]
                from execution.subscription import message_key

                frames.append(
                    dict(
                        kind="start",
                        key=message_key("second"),
                        phase="final_answer",
                        ns=frames[-1]["ns"],
                        end_ns=frames[-1]["ns"],
                        count=1,
                    )
                )
                meta.update(
                    failure="ambiguous message",
                    message_incident=dict(
                        schema="message-incident/1",
                        reason="different_id",
                        turn=failure["turn"],
                        frames=frames,
                        partial=message_key(altered["partial_response"]),
                    ),
                )
                _message_incident(
                    altered, dict(message_diagnostics="message-incident/1")
                )
                with self.assertRaisesRegex(ValueError, "legal terminal handoff"):
                    _message_incident(altered, registration["conditions"])
            self.assertFalse(outcome["valid"])
            self.assertEqual(raw["metadata"]["phase_error"]["reason"], phases)
            self.assertFalse(raw["tools"] or raw["submissions"] or raw["usage"])
            self.assertEqual(assess(raw, outcome)["recommendation"], "pause")
            self.assertEqual(calls.count("turn/start"), 1)
            with self.assertRaises((ValueError, FileNotFoundError)):
                approved(db, editing, None)
            return
        if phases and allowed and not ambiguous:
            from .verify import _turns
            from copy import deepcopy

            if phases == "chain":
                first = raw["metadata"]["commentary"]["turn-1"]
                self.assertEqual(len(first["additional"]), 6)
                historical = deepcopy(registration)
                historical["conditions"]["terminal_action"] = "matched-echo/1"
                with self.assertRaises(ValueError):
                    _turns(raw, historical, 30 * 60 * 10**9)
                for field, value in (
                    ("text", "tamper"),
                    ("item", first["item"]),
                    ("frames", []),
                ):
                    changed = deepcopy(raw)
                    changed["metadata"]["commentary"]["turn-1"]["additional"][-1][
                        field
                    ] = value
                    with self.assertRaises(ValueError):
                        _turns(changed, registration, 30 * 60 * 10**9)
            self.assertEqual(len(raw["metadata"]["commentary"]), 2)
            self.assertEqual(len(raw["usage"]), 2)
            self.assertEqual(
                sum(e["event"] == "first_visible" for e in raw["events"]), 2
            )
            for part, value in [
                ("item", "wrong"),
                ("terminal", "wrong"),
                ("text", "wrong"),
                ("frames", []),
                ("answer", []),
            ]:
                altered = deepcopy(raw)
                altered["metadata"]["commentary"]["turn-1"][part] = value
                with self.assertRaises(ValueError):
                    _turns(altered, registration, 30 * 60 * 10**9)
            altered = deepcopy(raw)
            del altered["metadata"]["commentary"]
            with self.assertRaises(ValueError):
                _turns(altered, registration, 30 * 60 * 10**9)
        if ambiguous:
            self.assertFalse(outcome["valid"])
            self.assertEqual(
                raw["metadata"]["message_incident"]["reason"], "text_mismatch"
            )
            self.assertEqual(assess(raw, outcome)["recommendation"], "pause")
            self.assertEqual(calls.count("turn/start"), 1)
            self.assertFalse(raw["tools"] or raw["submissions"] or raw["usage"])
            with self.assertRaisesRegex(ValueError, "already dispatched"):
                approved(db, reading, None)
            with self.assertRaises((ValueError, FileNotFoundError)):
                approved(db, editing, None)
            return
        self.assertIs(outcome["valid"], allowed)
        self.assertEqual(
            assess(raw, outcome)["recommendation"], "continue" if allowed else "pause"
        )
        self.assertEqual(calls.count("turn/start"), 2 if allowed else 1)
        self.assertEqual(len(raw["submissions"]), int(allowed))
        self.assertEqual(len(raw["tools"]), int(allowed))
        self.assertEqual(
            [s["index"] for s in raw["metadata"]["included"]],
            [0, 1, 4] if allowed else [0, 1],
        )
        self.assertEqual(
            [c["direct"]["index"] for c in raw["metadata"]["rechecks"]],
            [3, 6] if allowed else [3],
        )
        with self.assertRaisesRegex(ValueError, "already dispatched"):
            approved(db, reading, None)
        # Even a correct reading and two successful rechecks cannot replace independent review.
        with self.assertRaises((ValueError, FileNotFoundError)):
            approved(db, editing, None)

    def test_confirmed_turns_preserve_review_gate(self):
        self.exercise_confirmation(True)

    def test_denied_turn_preserves_hold(self):
        self.exercise_confirmation(False)

    def test_ambiguous_message_preserves_hold(self):
        self.exercise_confirmation(True, ambiguous=True)

    def test_echo_early_invalid_ack(self):
        self.exercise_confirmation(True, ordering="invalid_id")

    def test_echo_early_bound(self):
        self.exercise_confirmation(True, phases="chain", ordering="valid")

    def test_echo_early_foreign(self):
        self.exercise_confirmation(True, ordering="mismatch")

    def test_echo_early_visible(self):
        self.exercise_confirmation(True, ordering="visible")

    def test_echo_early_overflow(self):
        self.exercise_confirmation(True, ordering="overflow")

    def test_echo_chain(self):
        self.exercise_confirmation(True, phases="chain")

    def test_echo_chain_overflow(self):
        self.exercise_confirmation(True, phases="overflow")

    def test_echo_chain_conflict(self):
        self.exercise_confirmation(True, phases="chain_conflict")

    def test_echo_chain_missing(self):
        self.exercise_confirmation(True, phases="chain_missing")

    def test_echo_extra_item(self):
        self.exercise_confirmation(True, phases="extra_item")

    def test_echo_empty_delta(self):
        self.exercise_confirmation(True, phases="empty_delta")

    def test_echo_incomplete_terminal(self):
        self.exercise_confirmation(True, phases="unbound_terminal")

    def test_echo_interrupted_terminal(self):
        self.exercise_confirmation(True, phases="interrupted")

    def test_echo_changed(self):
        self.exercise_confirmation(True, phases="changed")

    def test_echo_omitted(self):
        self.exercise_confirmation(True, phases="omitted")

    def test_echo_reverse(self):
        self.exercise_confirmation(True, phases="reverse")

    def test_echo_delivers_once(self):
        self.exercise_confirmation(True, phases="matched")

    def test_echo_requires_affirmative_capacity(self):
        self.exercise_confirmation(False, phases="matched")

    def test_echo_disagreement_holds(self):
        self.exercise_confirmation(True, phases="different_actions")

    def test_echo_final_stream_disagreement_holds(self):
        self.exercise_confirmation(True, ambiguous=True, phases="matched")

    def test_commentary_alone_holds(self):
        self.exercise_confirmation(True, phases="missing_terminal")


class MessageFraming(unittest.TestCase):
    def test_usage_validation(self):
        from execution.subscription import normalized

        for totals in (
            {"invalid": 123},
            dict(inputTokens=10, outputTokens=0),
            dict(inputTokens=True, outputTokens=1),
            dict(inputTokens=5, outputTokens=1, cachedInputTokens=6),
            dict(inputTokens=1, outputTokens=1, reasoningOutputTokens=99),
        ):
            with self.assertRaises(ProviderError):
                _Subscription.validate_usage(
                    totals, normalized(totals, {}, "t", "model", None)[1]
                )

    def test_untrusted_phase_is_rejected_without_payload(self):
        for phase in ("partial_answer", "untrusted-input"):
            agent = _Subscription("gpt-6.3-astra", "low", None)
            agent.meta["thread"] = "fixture"
            agent.rpc = lambda *args: {"turn": {"id": "t"}}
            agent.check = lambda deadline: 0
            agent.service_check = lambda deadline: None
            agent.events.put(
                json.dumps(
                    dict(
                        method="item/started",
                        params=dict(
                            threadId="fixture",
                            turnId="t",
                            item=dict(type="agentMessage", id="i", phase=phase),
                        ),
                    )
                )
            )
            with self.assertRaisesRegex(ProviderError, "message phase conflict"):
                agent.next([dict(content="offline")], None, 2)
            self.assertEqual(agent.meta["phase_error"]["reason"], "unsupported_phase")
            self.assertNotIn("untrusted-input", json.dumps(agent.meta))

    def test_rejections(self):
        from copy import deepcopy
        from .verify import _message_incident

        conditions = dict(message_diagnostics="message-incident/1")

        def packet(kind, key="id", value="x"):
            if kind == "delta":
                return "item/agentMessage/delta", dict(itemId=key, delta=value)
            return "item/" + kind, dict(
                item=dict(type="agentMessage", id=key, text=value, phase="final_answer")
            )

        start = packet("started")
        delta = packet("delta")
        complete = packet("completed")
        for reason, sequence in {
            "invalid_id": [packet("started", None)],
            "reused_id": [packet("delta", "prior")],
            "different_id": [delta, packet("started", "untrusted-input")],
            "after_completion": [start, delta, complete, delta],
            "duplicate_start": [start, delta, start],
            "late_start": [delta, start],
            "invalid_text": [delta, packet("completed", value=42)],
            "text_mismatch": [
                start,
                delta,
                delta,
                packet("completed", value="untrusted-input"),
            ],
        }.items():
            with self.subTest(reason=reason):
                agent = _Subscription("gpt-6.3-astra", "low", None)
                agent.meta["thread"] = "fixture"
                agent.seen_items.add("prior")
                agent.rpc = lambda *args: {"turn": {"id": "turn"}}
                agent.check = lambda deadline: 0
                agent.service_check = lambda deadline: None
                agent.mark = lambda *args, **kwargs: None
                for method, params in sequence:
                    agent.events.put(
                        json.dumps(
                            dict(
                                method=method,
                                params=dict(
                                    threadId="fixture", turnId="turn", **params
                                ),
                            )
                        )
                    )
                with self.assertRaisesRegex(ProviderError, "ambiguous message"):
                    agent.next([dict(content="offline")], None, 2)
                self.assertFalse(agent.requests)
                trace = agent.meta["message_incident"]
                self.assertEqual(trace["reason"], reason)
                self.assertNotIn("untrusted-input", json.dumps(trace))
                events = [dict(event="request_accepted", turn="turn", ns=0)]
                if agent.partial:
                    events.append(dict(event="first_visible", item="id", ns=10**10))
                events.extend([dict(event="interrupted", ns=10**11), {}, {}])
                raw = dict(
                    metadata=dict(failure="ambiguous message", message_incident=trace),
                    events=events,
                    partial_response="".join(agent.partial),
                    invalid="ProviderError",
                    incomplete=True,
                    status="invalid",
                    raw_usage=[dict(item="prior")],
                )
                _message_incident(raw, conditions)
                if reason == "after_completion":
                    bad = deepcopy(raw)
                    bad["metadata"]["message_incident"]["frames"][-1].update(
                        ns=10**11, end_ns=10**11
                    )
                    with self.assertRaisesRegex(ValueError, "message timing"):
                        _message_incident(bad, conditions)
                with self.assertRaises(ValueError):
                    _message_incident(raw, {})
                for field, value in [
                    ("turn", "other"),
                    ("partial", "bad"),
                    ("reason", "other"),
                    ("frames", []),
                    ("raw", "secret"),
                ]:
                    tamper = deepcopy(raw)
                    tamper["metadata"]["message_incident"][field] = value
                    with self.assertRaises(ValueError):
                        _message_incident(tamper, conditions)
                del raw["metadata"]["message_incident"]
                _message_incident(raw, {})
                with self.assertRaises((KeyError, ValueError)):
                    _message_incident(raw, conditions)
