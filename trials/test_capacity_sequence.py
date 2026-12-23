"""Replay the subscription turn loop with queued packets only."""

from copy import deepcopy
import json
import time
from unittest import TestCase
from unittest.mock import patch

from execution.provider import ProviderError
from .session import _Subscription
from .test_trials import FINISH, scripted_access
from .verify import access


def notice(limits, **extra):
    return dict(
        method="account/rateLimits/updated", params=dict(rateLimits=limits, **extra)
    )


class CapacitySequence(TestCase):
    def setUp(self):
        a = self.agent = _Subscription("fixture", "low", None)
        scripted_access(a)
        a.meta["thread"] = "fixture"
        a.meta["included"].pop()
        limits = a.meta["limits"].pop()
        limits["secondary"] = dict(limits["primary"], usedPercent=20)
        a.service_check = lambda deadline: a.meta["included"][-1].update(
            service="a" * 64
        )
        a.capacity_confirmation = "direct-recheck/2"
        self.conditions = dict(
            model=a.model,
            reasoning="low",
            service="default",
            image="fixture",
            service_identity="a" * 64,
            capacity_confirmation=a.capacity_confirmation,
        )
        self.started = time.time_ns()
        self.events = [dict(event="opened", ns=0)]
        origin = time.monotonic_ns()
        a.utc_origin_ns = self.started - origin
        a.mark = lambda name, **kw: self.events.append(
            dict(event=name, ns=time.monotonic_ns() - origin, **kw)
        )
        self.preflight = dict(
            ordinaryUsageAllowed=True,
            rateLimits=limits,
            rateLimitsByLimitId=dict(codex=limits),
        )
        self.after = deepcopy(self.preflight)
        self.first = deepcopy(dict(limits, spendControlReached=None))
        self.second = deepcopy(self.first)
        self.calls = []
        self.account = dict(a.meta["account"], id="private")
        self.confirm_account = self.account.copy()
        self.details = {}
        self.confirm_details = {}

    def run_turn(self, *, notices=None, inject=None, early=None, envelope=None):
        a = self.agent
        if notices is None:
            notices = [notice(self.first), notice(self.second)]
        ack = dict(threadId="fixture", turnId="t")
        packets = {
            1: [dict(id=1, result=dict(account=self.account, **self.details))],
            2: [dict(id=2, result=self.preflight)],
            3: [
                dict(id=3, result=dict(turn=dict(id="t"))),
                *notices,
                dict(
                    method="item/completed",
                    params=dict(
                        ack, item=dict(type="agentMessage", id="m", text=FINISH)
                    ),
                ),
                dict(
                    method="thread/tokenUsage/updated",
                    params=dict(
                        ack, tokenUsage=dict(total=dict(inputTokens=70, outputTokens=8))
                    ),
                ),
                dict(
                    method="turn/completed",
                    params=dict(ack, turn=dict(id="t", status="completed")),
                ),
            ],
            4: [
                dict(
                    id=4,
                    result=dict(account=self.confirm_account, **self.confirm_details),
                )
            ],
            5: [dict(id=5, result=self.after)],
        }
        if inject:
            group, position, packet = inject
            packets[group].insert(position, packet)
        if early is not None:
            # Move an otherwise valid reply ahead of its own request. There
            # will be no duplicate on the wire to expose the stale packet.
            reply = packets[early].pop()
            if early == 1:
                a.events.put(json.dumps(reply))
            else:
                packets[early - 1].append(reply)
        if envelope:
            group, fields = envelope
            packets[group][0].update(fields)

        def send(id, method, params):
            self.calls.append(method)
            if method == "account/rateLimits/read":
                self.assertEqual(params, dict(supportsLunaReserve=False))
            for packet in packets[id]:
                a.events.put(json.dumps(packet))

        a.send = send
        with patch.object(a, "rpc", wraps=a.rpc) as rpc:
            self.assertEqual(a.next([dict(content="offline")], None, 2), FINISH)
            self.assertEqual(len({call.args[2] for call in rpc.call_args_list}), 1)
        a.mark("action")
        return dict(
            invalid=False,
            metadata=a.meta,
            events=self.events,
            started_utc_ns=self.started,
            usage=a.requests,
            timing=dict(ceiling_ns=2 * 10**9),
        )

    def reject(self, **kw):
        with self.assertRaises(ProviderError):
            self.run_turn(**kw)
        self.assertFalse(self.agent.requests or self.agent.log)
        self.assertLessEqual(self.calls.count("turn/start"), 1)

    def test_timely_pair(self):
        self.second["primary"]["resetsAt"] += 2
        self.second["secondary"]["resetsAt"] -= 2
        scope = dict(threadId="fixture", turnId="t")
        delta = dict(
            method="item/agentMessage/delta",
            params=dict(scope, itemId="m", delta=FINISH),
        )
        raw = self.run_turn(
            notices=[notice(self.first, **scope), delta, notice(self.second, **scope)]
        )
        access(raw, self.conditions)
        self.assertEqual(
            self.calls,
            [
                "account/read",
                "account/rateLimits/read",
                "turn/start",
                "account/read",
                "account/rateLimits/read",
            ],
        )
        meta = raw["metadata"]
        self.assertNotIn("private", str(meta))
        self.assertEqual(meta["limits"][2:4], [self.first, self.second])
        (check,) = meta["rechecks"]
        self.assertEqual(
            [check[k] for k in ("capacity", "notification", "second_notification")],
            [1, 2, 3],
        )
        self.assertEqual(check["direct"]["index"], 4)
        self.assertLessEqual(check["notification_ns"], check["second_notification_ns"])
        with self.assertRaises(ValueError):
            access(raw, dict(self.conditions, capacity_confirmation="direct-recheck/1"))

    def test_lone_notification_stays_compatible(self):
        raw = self.run_turn(notices=[notice(self.first)])
        self.assertNotIn("second_notification", self.agent.meta["rechecks"][0])
        access(raw, self.conditions)
        access(raw, dict(self.conditions, capacity_confirmation="direct-recheck/1"))

    def test_changed_or_unknown(self):
        for key, value in [
            ("primary", dict(self.second["primary"], usedPercent=11)),
            ("secondary", dict(self.second["secondary"], usedPercent=20.0)),
            ("secondary", None),
            (
                "primary",
                dict(
                    self.second["primary"],
                    resetsAt=self.first["primary"]["resetsAt"] + 3,
                ),
            ),
            ("limitName", None),
            ("credits", dict(self.second["credits"], balance="0.0")),
            ("normalModelSlug", "other"),
            ("limitId", "other"),
            ("ordinaryUsageAllowed", True),
            ("spendControlReached", True),
            ("spendControlReached", False),
        ]:
            with self.subTest(key=key, value=value):
                self.setUp()
                self.second[key] = value
                self.reject()
                self.assertEqual(len(self.calls), 3)
        self.setUp()
        del self.second["spendControlReached"]
        self.reject()

    def test_bounded_pending_sequence(self):
        for args in [
            dict(turnId="other"),
            dict(threadId="other"),
            dict(turnId="t"),
            dict(ordinaryUsageAllowed=True),
        ]:
            with self.subTest(args=args):
                self.setUp()
                self.reject(notices=[notice(self.first), notice(self.second, **args)])
        for group, position in [(3, 0), (3, 3), (3, 6), (4, 0), (5, 0), (5, 1)]:
            with self.subTest(group=group, position=position):
                self.setUp()
                self.reject(inject=(group, position, notice(self.first)))
        self.setUp()
        self.reject(inject=(5, 1, dict(id=5, result=self.after)))
        self.setUp()
        self.reject(inject=(3, 2, notice(self.preflight["rateLimits"])))
        self.setUp()
        self.reject(
            notices=[
                notice(self.first),
                dict(notice(self.second), ordinaryUsageAllowed=False),
            ]
        )
        self.setUp()
        self.reject(
            inject=(
                4,
                0,
                dict(
                    method="account/updated",
                    params=dict(authMode="chatgpt", planType="promax"),
                ),
            )
        )

    def test_deadline_holds_response(self):
        with patch(
            "trials.session.time.monotonic",
            side_effect=lambda: 4 if len(self.calls) == 5 else 1,
        ):
            self.reject()
        self.assertIn("withheld", self.agent.meta)
        self.assertNotIn("confirmed", self.agent.meta["rechecks"][0])

    def test_cannot_use_an_early_reply(self):
        for rpc in (1, 2, 4, 5):
            with self.subTest(rpc=rpc):
                self.setUp()
                self.reject(early=rpc)
                self.assertEqual(len(self.calls), rpc - 1)

    def test_standalone_preflight(self):
        for fault in (None, "early", "duplicate", "conflict"):
            with self.subTest(fault=fault):
                self.setUp()
                a = self.agent

                def send(id, **kw):
                    account = dict(account=self.account, requiresOpenaiAuth=True)
                    reply = dict(jsonrpc="2.0", id=2, result=self.preflight)
                    if id == 1:
                        a.events.put(json.dumps(dict(id=1, result=account)))
                        if fault == "early":
                            a.events.put(json.dumps(reply))
                    elif fault != "early":
                        if fault == "conflict":
                            reply["ordinaryUsageAllowed"] = False
                        a.events.put(json.dumps(reply))
                        if fault == "duplicate":
                            a.events.put(json.dumps(reply))

                a.send = send
                if fault:
                    with self.assertRaises(ProviderError):
                        a.check(time.monotonic() + 1)
                else:
                    self.assertEqual(a.check(time.monotonic() + 1), 1)

    def test_account_ids_match_in_memory_only(self):
        for account_id, route in (
            ("private-route", "other"),
            (1, 1),
            (False, False),
            ("", ""),
            (None, None),
            ("private-route", "private-route"),
        ):
            with self.subTest(account_id=account_id, route=route):
                self.setUp()
                self.account["accountId"] = self.confirm_account["accountId"] = (
                    account_id
                )
                self.preflight["accountId"] = self.after["accountId"] = route
                if account_id == route == "private-route":
                    access(self.run_turn(), self.conditions)
                else:
                    self.reject()
                self.assertNotIn("private", str(self.agent.meta))
        self.setUp()
        self.first["primary"]["accountId"] = "private-route"
        self.reject()
        self.assertNotIn("private", str(self.agent.meta))

    def test_conflicting_nested_metadata(self):
        for field in ("rateLimitResetCredits", "rateLimitUpsell"):
            self.setUp()
            self.after[field] = [dict(details=dict(spendControlReached=True))]
            self.reject()
        self.setUp()
        self.first["limitName"] = self.second["limitName"] = dict(
            spendControlReached=True
        )
        self.reject()

    def workspace_route(self):
        self.account = dict(
            self.agent.meta["account"], email="private-email", workspaceName=None
        )
        self.confirm_account = self.account.copy()
        self.details = dict(
            requiresOpenaiAuth=True,
            userId="private-user",
            workspaceRouting=dict(
                chatgptAccountId="private-route",
                backendOrigin="private-origin",
                accountRoutingOverride="private-override",
            ),
        )
        self.confirm_details = deepcopy(self.details)
        self.preflight.update(
            accountId="private-route",
            rateLimitResetCredits=dict(availableCount=0, credits=[]),
            rateLimitUpsell=None,
        )
        self.after = deepcopy(self.preflight)

    def test_workspace_route_and_reset_offer(self):
        self.workspace_route()
        raw = self.run_turn()
        access(raw, self.conditions)
        self.assertNotIn("private", str(raw))
        for key in ("chatgptAccountId", "backendOrigin", "accountRoutingOverride"):
            self.setUp()
            self.workspace_route()
            self.confirm_details["workspaceRouting"][key] = "changed"
            self.reject()
            self.assertNotIn("private", str(self.agent.meta))
        for change in (
            lambda f: f.confirm_details.update(userId="other"),
            lambda f: f.details.update(userId=False),
            lambda f: f.details["workspaceRouting"].update(spendControlReached=True),
            lambda f: f.details["workspaceRouting"].update(backendOrigin=""),
            lambda f: f.preflight.update(accountId="other"),
            lambda f: f.after["rateLimitResetCredits"].update(availableCount=True),
            lambda f: f.after["rateLimitResetCredits"].update(credits={}),
            lambda f: f.after["rateLimitResetCredits"].update(
                credits=[dict(spendControlReached=True)]
            ),
        ):
            self.setUp()
            self.workspace_route()
            change(self)
            self.reject()
            self.assertNotIn("private", str(self.agent.meta))

    def test_confirmation_clock_and_expiry(self):
        with patch(
            "trials.session.time.time_ns", return_value=self.started + 900_000_000
        ):
            raw = self.run_turn()
            access(raw, self.conditions)
        self.setUp()
        with patch(
            "trials.session.time.time_ns",
            side_effect=lambda: (
                self.started + (1000 * 10**9 if len(self.calls) == 5 else 0)
            ),
        ):
            self.reject()
        self.assertIn("withheld", self.agent.meta)
        self.setUp()
        self.agent.utc_origin_ns += 1000 * 10**9
        self.reject()
        self.assertIn("withheld", self.agent.meta)

    def test_conflicting_envelopes(self):
        for rpc in (1, 2, 4, 5):
            with self.subTest(rpc=rpc):
                self.setUp()
                self.reject(
                    envelope=(
                        rpc,
                        dict(ordinaryUsageAllowed=False, spendControlReached=True),
                    )
                )
        self.setUp()
        self.reject(
            envelope=(
                4,
                dict(
                    result=dict(
                        account=self.confirm_account, ordinaryUsageAllowed=False
                    )
                ),
            )
        )
        self.setUp()
        self.reject(envelope=(5, dict(jsonrpc="1.0")))

    def test_unknown_account_signal(self):
        bad = dict(
            method="account/quota/updated", params=dict(ordinaryUsageAllowed=False)
        )
        self.reject(inject=(3, 2, bad))

    def test_provider_emission_time_only_on_notifications(self):
        status = dict(method="remoteControl/status/changed", params={}, emittedAtMs=0)
        notices = [
            dict(notice(self.first), emittedAtMs=123),
            dict(notice(self.second), emittedAtMs=456),
        ]
        raw = self.run_turn(inject=(1, 0, status), notices=notices)
        access(raw, self.conditions)
        for bad in (True, -1, 1.0, None, "123"):
            with self.subTest(stamp=bad):
                self.setUp()
                self.reject(inject=(1, 0, dict(status, emittedAtMs=bad)))
                self.setUp()
                self.reject(notices=[dict(notice(self.first), emittedAtMs=bad)])
        self.setUp()
        self.reject(envelope=(5, dict(emittedAtMs=0)))

    def test_nested_conflicts(self):
        for field, extras in (
            ("primary", dict(spendControlReached=True)),
            ("secondary", dict(ordinaryUsageAllowed=False)),
            ("credits", dict(ordinaryUsageAllowed=False)),
        ):
            for stage in ("preflight", "notices", "after"):
                with self.subTest(field=field, stage=stage):
                    self.setUp()
                    if stage == "notices":
                        self.first[field].update(extras)
                        self.second[field].update(extras)
                    else:
                        getattr(self, stage)["rateLimits"][field].update(extras)
                    self.reject()

    def test_replay_rejects_identical_nested_conflict(self):
        raw = self.run_turn()
        for sample in raw["metadata"]["limits"][2:4]:
            sample["primary"]["spendControlReached"] = True
        with self.assertRaises(ValueError):
            access(raw, self.conditions)

    def test_confirmation_must_precede_delivery(self):
        for count in (1, 2):
            self.setUp()
            raw = self.run_turn(notices=[notice(self.first)] * count)
            for stamp in (
                self.started - 1,
                self.started + raw["events"][-1]["ns"] + 900_000_000,
            ):
                with self.subTest(count=count, stamp=stamp):
                    raw["metadata"]["rechecks"][0]["confirmed_utc_ns"] = stamp
                    with self.assertRaises(ValueError):
                        access(raw, self.conditions)
        self.setUp()
        raw = self.run_turn(notices=[notice(self.first)])
        raw["metadata"]["rechecks"][0]["confirmed_utc_ns"] = self.started + 900_000_000
        access(raw, dict(self.conditions, capacity_confirmation="direct-recheck/1"))

    def test_direct_denials(self):
        for stage in ("preflight", "after"):
            for change in (
                dict(ordinaryUsageAllowed=None),
                dict(ordinaryUsageAllowed=False),
                dict(ordinaryUsageAllowed=1),
                dict(rateLimitsByLimitId={}),
            ):
                with self.subTest(stage=stage, change=change):
                    self.setUp()
                    getattr(self, stage).update(change)
                    self.reject()
                    self.assertEqual(
                        self.calls.count("turn/start"), int(stage == "after")
                    )
        self.setUp()
        self.confirm_account["id"] = "changed"
        self.reject()
        self.setUp()
        self.after["rateLimits"]["spendControlReached"] = None
        self.reject()

    def test_replay_requires_exact_binding(self):
        raw = self.run_turn()
        access(raw, self.conditions)
        for change in (
            dict(notification=1),
            dict(second_notification=2),
            dict(second_notification=4),
            dict(second_notification=3.0),
            dict(third_notification=4),
            dict(capacity=0),
            dict(turn="later"),
            dict(notification_ns=-1),
            dict(second_notification_ns=True),
            dict(notification_ns=10, second_notification_ns=9),
            dict(second_notification_ns=raw["events"][-1]["ns"]),
            dict(confirmed=False),
            dict(confirmed_utc_ns=self.started - 2 * 10**9),
            dict(direct=dict(index=3, allowed=True, consistent=True)),
            dict(direct=dict(index=4, allowed=1, consistent=True)),
        ):
            with self.subTest(change=change):
                bad = deepcopy(raw)
                bad["metadata"]["rechecks"][0].update(change)
                with self.assertRaises(ValueError):
                    access(bad, self.conditions)
        for change in (
            lambda m: m["rechecks"].append(m["rechecks"][0]),
            lambda m: m["rechecks"][0].pop("second_notification_ns"),
            lambda m: m["included"][1].update(allowed=False),
            lambda m: m["limits"][3].update(limitName="changed"),
            lambda m: m["limits"][3]["secondary"].update(usedPercent=20.0),
            lambda m: m["limits"][2].update(spendControlReached=False),
            lambda m: m["limits"][4].update(spendControlReached=None),
            lambda m: m["limits"].insert(3, m["limits"][1]),
        ):
            bad = deepcopy(raw)
            change(bad["metadata"])
            with self.assertRaises(ValueError):
                access(bad, self.conditions)
