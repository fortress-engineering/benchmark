"""Check that metadata monitoring cannot issue turns or grant authority."""

from copy import deepcopy
from pathlib import Path
from tempfile import TemporaryDirectory
from time import time, time_ns
from unittest import TestCase
from unittest.mock import patch

from campaigns import availability as a
from campaigns.archive import fingerprint
from execution.provider import ProviderError
from trials.test_trials import scripted_access


class Monitoring(TestCase):
    def sample(self):
        p = a.Probe(a.MODEL, "low", None)
        scripted_access(p)
        p.meta["thread"] = "test"
        p.meta["included"].pop()
        p.meta["limits"].pop()
        row = dict(
            model=a.MODEL, supportedReasoningEfforts=[dict(reasoningEffort="low")]
        )
        service = fingerprint(row)
        p.meta["service"] = p.meta["included"][0]["service"] = service
        record = dict(
            schema="availability/1",
            capacity_confirmation="direct-recheck/2",
            state="available",
            dispatch_authorized=False,
            service=service,
            client="c",
            usage_rows=0,
            closed_ns=time_ns(),
            meta=p.meta,
            pages=[
                dict(
                    request=dict(includeHidden=False, cursor=None, limit=20),
                    rows=[row],
                    cursor="next",
                ),
                dict(
                    request=dict(includeHidden=False, cursor="next", limit=20),
                    rows=[],
                    cursor=None,
                ),
            ],
        )
        return record

    def test_catalog_and_eligibility(self):
        record = self.sample()
        a.check(record, "c", record["service"])
        for change in (
            lambda r: r.update(usage_rows=1),
            lambda r: r.update(client="other"),
            lambda r: r["pages"][-1].update(cursor="late"),
            lambda r: r["pages"][1]["request"].update(cursor="other"),
            lambda r: r["pages"][1].update(rows=r["pages"][0]["rows"]),
            lambda r: r["meta"]["included"][0].update(allowed=None),
            lambda r: r["meta"]["limits"][0].update(spendControlReached=None),
            lambda r: r["meta"]["limits"][0]["credits"].update(hasCredits=True),
            lambda r: r["meta"]["limits"][0]["primary"].update(usedPercent=95),
            lambda r: r["meta"]["isolation"].update(reasoningEffort="high"),
        ):
            row = deepcopy(record)
            change(row)
            with (
                self.subTest(line=change.__code__.co_firstlineno),
                self.assertRaises((ValueError, ProviderError)),
            ):
                a.check(row, "c", record["service"])

    def test_never_sends_turn(self):
        p = a.Probe(a.MODEL, "low", None)
        for method in ("turn/start", "turn/resume", "account/login/start", ""):
            with self.assertRaisesRegex(ValueError, "metadata requests only"):
                p.send(method=method)

    def test_rpc_authorization_and_routing(self):
        limits = self.sample()["meta"]["limits"][0]
        acc = dict(
            account=dict(type="chatgpt", planType="promax", accountId="A"),
            accountId="A",
        )
        direct = dict(
            rateLimits=limits,
            rateLimitsByLimitId=dict(codex=limits),
            ordinaryUsageAllowed=True,
            accountId="A",
        )
        p = a.Probe(a.MODEL, "low", None)
        self.assertTrue(p.strict_capacity)
        with patch.object(p, "rpc", side_effect=[acc, direct]) as rpc:
            self.assertEqual(p.check(10**10), 0)
            self.assertEqual(rpc.call_args.args[1], dict(supportsLunaReserve=False))
        for bad in (
            dict(accountId="B"),
            dict(ordinaryUsageAllowed=None),
            dict(rateLimitUpsell={"offer": True}),
            dict(
                rateLimitResetCredits=dict(
                    availableCount=1, credits=[dict(ordinaryUsageAllowed=True)]
                )
            ),
        ):
            probe = a.Probe(a.MODEL, "low", None)
            with (
                self.subTest(update=bad),
                patch.object(probe, "rpc", side_effect=[acc, direct | bad]),
                self.assertRaises(ProviderError),
            ):
                probe.check(10**10)
        with (
            patch.object(p, "rpc", return_value=dict(acc, accountId="B")),
            self.assertRaises(ProviderError),
        ):
            p.check(10**10)

    def test_subsequent_capacity_is_a_new_check(self):
        old = self.sample()
        limits = old["meta"]["limits"][0]
        old["state"] = "capacity"
        limits["primary"].update(usedPercent=95)
        limits["secondary"] = dict(usedPercent=99, resetsAt=int(time()) + 1800)
        fresh = self.sample()
        log, delays = [], []
        with patch.object(
            a, "observe", side_effect=[old, dict(state="external-service"), fresh]
        ):
            self.assertIs(
                a.wait_available(
                    "c", "s", log.append, deadline=time() + 3600, sleep=delays.append
                ),
                fresh,
            )
        self.assertEqual(len(log), 3)
        self.assertLess(abs(delays[0] - 1802), 3)
        self.assertEqual(delays[1], 120)
        self.assertEqual(old["state"], "capacity")

    def test_uncertainty_prevents_resume(self):
        for state in (
            "environment",
            "billing",
            "unknown",
            "capacity",
            "external-service",
        ):
            log = []
            with (
                patch.object(
                    a, "observe", return_value=dict(state=state, meta={"limits": []})
                ),
                self.assertRaises(ValueError),
            ):
                a.wait_available(
                    "c", "s", log.append, deadline=time() + 5, sleep=self.fail
                )
            self.assertEqual(len(log), 1)

    def test_exclusive_lease_and_crash_release(self):
        with TemporaryDirectory() as tmp:
            path = Path(tmp).resolve() / "lease"
            with self.assertRaisesRegex(RuntimeError, "interrupted"):
                with a.exclusive(path):
                    with self.assertRaises(OSError), a.exclusive(path):
                        self.fail("concurrent controller")
                    raise RuntimeError("interrupted")
            with a.exclusive(path):
                self.assertTrue(path.exists())
