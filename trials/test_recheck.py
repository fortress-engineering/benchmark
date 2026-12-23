"""No client process. Only queued protocol events and fixed counters."""

from copy import deepcopy
import json
import time
from unittest import TestCase
from execution.provider import ProviderError
from measurements.interference import _capacity
from .session import _Subscription
from .test_trials import scripted_access, FINISH
from .verify import access


class Recheck(TestCase):
    def setUp(self):
        a = self.a = _Subscription("gpt-6.3-astra", "low", None)
        scripted_access(a)
        a.meta["thread"] = "fixture"
        a.meta["limits"].pop()
        a.meta["included"].pop()
        self.conditions = dict(
            service_identity="a" * 64,
            model=a.model,
            reasoning="low",
            service="default",
            image="fixture",
            capacity_confirmation="direct-recheck/1",
        )
        self.events = []
        a.mark = lambda name, **kw: self.events.append(dict(event=name, **kw))
        self.limits = limits = a.meta["limits"][0]
        self.start = time.time_ns()
        limits["primary"].update(
            windowDurationMins=10080, resetsAt=int(time.time()) + 600
        )
        self.good = dict(
            rateLimits=limits,
            rateLimitsByLimitId=dict(codex=limits),
            ordinaryUsageAllowed=True,
        )
        self.update = dict(limits, spendControlReached=None)
        self.after = deepcopy(self.good)
        self.sent = []

        a.service_check = lambda deadline: a.meta["included"][-1].update(
            service="a" * 64
        )

    def run_case(
        self,
        *,
        repeat=False,
        delay=False,
        extra=None,
        mismatched=False,
        changed=False,
        duplicate=False,
    ):
        a = self.a

        groups = {i: [] for i in range(1, 6)}
        group = 1

        def enqueue(**v):
            groups[group].append(json.dumps(v))

        def send(id, method, params):
            self.sent.append(method)
            for packet in groups[id]:
                a.events.put(packet)

        a.send = send

        def packet(method, **p):
            enqueue(method=method, params=dict(threadId="fixture", turnId="t", **p))

        account = dict(account=a.meta["account"])
        enqueue(id=1, result=account)
        group = 2
        enqueue(id=2, result=self.good)
        group = 3
        enqueue(id=3, result=dict(turn=dict(id="t")))
        packet("item/agentMessage/delta", itemId="item", delta=FINISH)
        for _ in range(2 if repeat else 1):
            enqueue(
                method="account/rateLimits/updated",
                params=dict(rateLimits=self.update, **(extra or {})),
            )
        packet("item/completed", item=dict(id="item", type="agentMessage", text=FINISH))
        packet(
            "thread/tokenUsage/updated",
            tokenUsage=dict(total=dict(inputTokens=58, outputTokens=7)),
        )
        packet("turn/completed", turn=dict(id="t", status="completed"))
        group = 4
        enqueue(
            id=4,
            result=dict(account=dict(a.meta["account"], id="other"))
            if changed
            else account,
        )
        group = 5
        if mismatched:
            enqueue(id=999, result=dict(ordinaryUsageAllowed=False))
        if duplicate:
            groups[5].append(
                '{"id":5,"result":{"ordinaryUsageAllowed":false,"ordinaryUsageAllowed":true}}'
            )
        if not delay:
            enqueue(id=5, result=self.after)
        if getattr(self, "queued", False):
            enqueue(id=5, result=dict(ordinaryUsageAllowed=False))
        return a.next([dict(content="offline")], None, 0.1 if delay else 2)

    def test_confirm(self):
        self.assertEqual(self.run_case(), FINISH)
        self.assertEqual(
            self.sent,
            [
                "account/read",
                "account/rateLimits/read",
                "turn/start",
                "account/read",
                "account/rateLimits/read",
            ],
        )
        self.events[1]["ns"] = 0
        self.events[0]["ns"] = 0
        self.events.append(dict(event="action", ns=time.time_ns() - self.start))
        raw = dict(
            invalid=False,
            metadata=self.a.meta,
            events=[dict(event="opened", ns=0), *self.events],
            started_utc_ns=self.start,
            usage=self.a.requests,
            timing=dict(ceiling_ns=900 * 10**9),
        )
        access(raw, self.conditions)
        for change in (
            dict(events=raw["events"][:-1]),
            dict(usage=[]),
            dict(metadata=dict(self.a.meta, failure="provider throttle")),
            dict(timing=dict(ceiling_ns=1)),
        ):
            with self.assertRaises(ValueError):
                access(dict(raw, **change), self.conditions)
        with self.assertRaises(ValueError):
            access(raw, dict(self.conditions, capacity_confirmation=None))
        signals = set()
        report = _capacity(self.a.meta, 1, signals)
        self.assertFalse(signals)
        self.assertEqual(report["checks"], 3)
        self.assertEqual(report["samples"][2]["confirmed_by"], 3)
        self.assertIsNone(self.a.meta["limits"][2]["spendControlReached"])
        for field, value in [
            ("notification", 1),
            ("capacity", 0),
            ("turn", "other"),
            ("duration_ns", -1),
            ("duration_ns", 10**18),
            ("direct", dict(index=3, allowed=1, consistent=True)),
        ]:
            bad = deepcopy(raw)
            bad["metadata"]["rechecks"][0][field] = value
            with self.assertRaises(ValueError):
                access(bad, self.conditions)
        for index in (0, 1, 3):
            bad = deepcopy(raw)
            bad["metadata"]["limits"][index]["spendControlReached"] = None
            with self.assertRaises(ValueError):
                access(bad, self.conditions)
        del self.a.meta["rechecks"]
        with self.assertRaises(ValueError):
            access(raw, self.conditions)
        _capacity(self.a.meta, 1, signals)
        self.assertIn("capacity_unconfirmed", signals)

    def reject(self, **kw):
        with self.assertRaises(ProviderError):
            self.run_case(**kw)
        self.assertEqual(self.sent.count("turn/start"), 1)
        self.assertFalse(self.a.requests)
        signals = set()
        _capacity(self.a.meta, 1, signals)
        self.assertTrue(signals)

    def test_duplicate(self):
        self.reject(repeat=True)

    def test_already_queued_denial(self):
        self.queued = True
        self.reject()

    def test_nested_permission(self):
        self.update["ordinaryUsageAllowed"] = False
        self.reject()

    def test_before_account(self):
        self.a.events.put(
            json.dumps(
                dict(
                    method="account/rateLimits/updated",
                    params=dict(rateLimits=dict(self.limits, spendControlReached=True)),
                )
            )
        )
        with self.assertRaises(ProviderError):
            self.run_case()
        self.assertNotIn("turn/start", self.sent)

    def test_expired_preflight(self):
        self.limits["primary"]["resetsAt"] = 1
        with self.assertRaises(ProviderError):
            self.run_case()
        self.assertNotIn("turn/start", self.sent)

    def test_contradictions(self):
        for bad in (
            dict(extra=dict(turnId="elsewhere")),
            dict(extra=dict(ordinaryUsageAllowed=False)),
            dict(mismatched=True),
            dict(duplicate=True),
            dict(changed=True),
        ):
            with self.subTest(bad=bad):
                self.setUp()
                self.reject(**bad)

    def test_dropped_window(self):
        self.update["secondary"] = dict(self.limits["primary"], usedPercent=94)
        self.reject()

    def test_stale_or_regressing(self):
        for change in (
            dict(resetsAt=1),
            dict(usedPercent=9),
            dict(windowDurationMins=2),
            dict(resetsAt=int(time.time()) + 200),
        ):
            with self.subTest(change=change):
                self.setUp()
                self.after["rateLimits"]["primary"].update(change)
                self.reject()

    def test_late(self):
        self.reject(delay=True)
        self.assertIn("withheld", self.a.meta)

    def test_denied(self):
        for change in (
            dict(ordinaryUsageAllowed=False),
            dict(ordinaryUsageAllowed=None),
            dict(rateLimitsByLimitId={}),
            dict(
                rateLimitsByLimitId=dict(codex=dict(self.limits, spendControlReached=0))
            ),
        ):
            with self.subTest(change=change):
                self.setUp()
                self.after.update(change)
                self.reject()

    def test_adverse_direct(self):
        for change in (
            dict(spendControlReached=None),
            dict(spendControlReached=True),
            dict(secondary=dict(usedPercent=95)),
            dict(credits=None),
        ):
            with self.subTest(change=change):
                self.setUp()
                limits = dict(self.limits, **change)
                self.after.update(
                    rateLimits=limits, rateLimitsByLimitId=dict(codex=limits)
                )
                self.reject()

    def test_adverse_notice(self):
        for change in (
            dict(spendControlReached=True),
            dict(rateLimitReachedType="limited"),
            dict(primary=dict(usedPercent=95)),
            dict(credits=None),
            dict(credits=dict(hasCredits=True, unlimited=False, balance="1")),
        ):
            with self.subTest(change=change):
                self.setUp()
                self.update.update(change)
                self.reject()
                self.assertEqual(len(self.sent), 3)

    def test_missing(self):
        del self.update["spendControlReached"]
        self.reject()
        self.assertEqual(len(self.sent), 3)

    def test_no_inflight(self):
        self.a.account = self.a.meta["account"]
        self.a.events.put(
            json.dumps(
                dict(
                    method="account/rateLimits/updated",
                    params=dict(rateLimits=self.update),
                )
            )
        )
        with self.assertRaises(ProviderError):
            self.a.receive(10**12)

    def test_pre_send_queue(self):
        for message in [
            dict(
                method="account/rateLimits/updated",
                params=dict(rateLimits=dict(self.limits, spendControlReached=flag)),
            )
            for flag in (True, None)
        ] + [
            dict(id=2, result=self.good),
            dict(
                method="account/updated",
                params=dict(authMode="apikey", planType="promax"),
            ),
        ]:
            with self.subTest(message=message):
                self.setUp()
                self.a.service_check = lambda deadline: self.a.events.put(
                    json.dumps(message)
                )
                with self.assertRaises(ProviderError):
                    self.run_case()
                self.assertNotIn("turn/start", self.sent)

    def test_preflight_shape_and_route(self):
        for field, value in (
            ("spendControlReached", True),
            ("rateLimitReachedType", True),
            ("accountId", "new-route"),
        ):
            with self.subTest(field=field):
                self.setUp()
                self.after[field] = value
                self.reject()
        self.setUp()
        self.after["rateLimitsByLimitId"]["other"] = dict(
            self.limits, spendControlReached=True
        )
        self.reject()

    def test_unknown_windows_or_fallback(self):
        for field, value in (
            ("individualLimit", dict(usedPercent=100)),
            ("normalModelSlug", "other"),
        ):
            with self.subTest(field=field):
                self.setUp()
                self.after["rateLimits"][field] = value
                self.reject()

    def test_dropped_before_request(self):
        self.a.meta["limits"][0] = dict(self.limits, secondary=self.limits["primary"])
        with self.assertRaises(ProviderError):
            self.run_case()
        self.assertNotIn("turn/start", self.sent)

    def test_cleanup_update(self):
        self.a.active_turn = "t"
        self.a.account = self.a.meta["account"]
        self.a.events.put(
            json.dumps(
                dict(
                    method="account/rateLimits/updated",
                    params=dict(rateLimits=self.update),
                )
            )
        )
        with self.assertRaises(ProviderError):
            self.a.close()
