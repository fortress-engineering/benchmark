"""Offline rejection controls for the prospective protocol. Never start a client."""

from copy import deepcopy
from unittest import TestCase
from unittest.mock import patch

from campaigns import interruptions, resumption, test_recovery
from campaigns.archive import fingerprint, identity
from campaigns.study import _History
from execution.provider import ProviderError
from execution.subscription import Codex
from trials import dispatch, verify
from trials.test_trials import scripted_access, scripted_turn
from trials.release import approved, conditions


class Interruptions(TestCase):
    def setUp(self):
        test = self.case = test_recovery.Recovery()
        self.addCleanup(test.doCleanups)
        test.setUp()
        self.db = test.db

    def interrupt(self, notifications=2, reason=interruptions.PROVIDER):
        def turn(agent, *args):
            if not agent.requests:
                return scripted_turn(agent, ['{"action":"list"}'], "censored")
            scripted_access(agent)
            i = len(agent.meta["limits"]) - 1
            agent.mark("request_sent", capacity=i)
            agent.meta["start_order"].append(dict(frames=[], reply=identity(b"stop")))
            agent.mark("request_accepted", thread="censored", turn="stop")
            if notifications:
                sample = dict(agent.meta["limits"][i], spendControlReached=None)
                agent.meta["limits"].extend([sample] * notifications)
                check = dict(capacity=i, notification=i + 1, turn="stop")
                if notifications == 2:
                    check.update(
                        second_notification=i + 2,
                        notification_ns=0,
                        second_notification_ns=1,
                    )
                agent.meta["rechecks"] = [check]
            raise ProviderError(reason)

        with patch.object(Codex, "next", turn):
            outcome = dispatch(
                self.db, self.case.edit if self.case.results else self.case.read
            )
        self.assertEqual(verify(self.db, fingerprint(outcome)), outcome)
        return self.db.load(outcome["receipt"], "trial-session/1")

    def inspect(self):
        h = _History(self.db, self.case.study)
        # Fixture allocation is at 0. The public classifier must reject that opening.
        return interruptions.inspect(h, 0, *h.pair(0))

    def test_separate_from_legacy(self):
        self.case.reading()
        raw = self.interrupt()
        before = fingerprint(raw)
        result = interruptions.unfinished(raw, conditions())
        self.assertEqual(
            result,
            dict(
                failure="provider interruption",
                pending=2,
                turn="stop",
                usage_complete=False,
                dispatch_authorized=False,
            ),
        )
        self.assertEqual(fingerprint(raw), before)
        with self.assertRaisesRegex(ValueError, "terminal opening"):
            self.inspect()
        with self.assertRaisesRegex(ValueError, "unqualified control interruption"):
            self.case.replay()

    def test_interrupted_confirmation(self):
        raw = self.interrupt(1, interruptions.CONFIRMATION)
        self.assertEqual(interruptions.unfinished(raw, conditions())["pending"], 1)

    def test_provider_without_notification(self):
        raw = self.interrupt(0)
        self.assertEqual(interruptions.unfinished(raw, conditions())["pending"], 0)
        raw["metadata"]["failure"] = interruptions.CONFIRMATION
        with self.assertRaises(ValueError):
            interruptions.unfinished(raw, conditions())

    def test_ambiguity_preserved(self):
        data = self.interrupt()
        for field, value in (
            ("invalid", None),
            ("invalid", "WorkerError"),
            ("synthetic", True),
            ("status", "timeout"),
            ("submissions", [{}]),
            ("incomplete", False),
            ("accounting", {}),
            ("partial_response", "x"),
        ):
            with self.subTest(field=field), self.assertRaises(ValueError):
                interruptions.unfinished(dict(data, **{field: value}), conditions())
        for mutate in (
            lambda m: m.update(failure="provider interruption "),
            lambda m: m.update(withheld={}),
            lambda m: m.update(message_incident={}),
            lambda m: m.update(phase_error={}),
            lambda m: m.update(effort="high"),
            lambda m: m.update(thread="alien"),
            lambda m: m.update(service="f" * 64),
            lambda m: m.update(ephemeral=False),
            lambda m: m["included"][-1].update(consistent=False),
            lambda m: m["included"][0].update(allowed=False),
            lambda m: m["included"].pop(),
            lambda m: m["rechecks"][-1].update(turn="alien"),
            lambda m: m["rechecks"][-1].update(capacity=1),
            lambda m: m["rechecks"][-1].update(confirmed=True),
            lambda m: m["rechecks"][-1].update(notification_ns=-1),
            lambda m: m["rechecks"][-1].update(second_notification_ns=10**17),
            lambda m: m["rechecks"][-1].update(second_notification_ns=True),
            lambda m: m["rechecks"][-1].update(second_notification=0),
            lambda m: m["limits"].append(m["limits"][-1]),
            lambda m: m["limits"][-1].update(spendControlReached=True),
            lambda m: m["limits"][-1]["credits"].update(hasCredits=True),
            lambda m: m["limits"][-1]["primary"].update(usedPercent=95),
            lambda m: m["limits"][0].update(spendControlReached=None),
            lambda m: m["limits"][-1].update(individualLimit=2),
        ):
            row = deepcopy(data)
            mutate(row["metadata"])
            with (
                self.subTest(line=mutate.__code__.co_firstlineno),
                self.assertRaises(ValueError),
            ):
                interruptions.unfinished(row, conditions())
        row = deepcopy(data)
        row["timing"]["elapsed_ns"] = row["timing"]["ceiling_ns"]
        with self.assertRaises(ValueError):
            interruptions.unfinished(row, conditions())
        row = deepcopy(data)
        row["usage"][-1]["request"] = "stop"
        with self.assertRaises(ValueError):
            interruptions.unfinished(row, conditions())
        for field in ("timeout", "submission", "first_visible", "action"):
            row = deepcopy(data)
            row["events"].insert(-3, dict(event=field, ns=row["events"][-4]["ns"]))
            with self.assertRaises(ValueError):
                interruptions.unfinished(row, conditions())

    def test_unfavorable_outcomes_cannot_enter_incident_route(self):
        valid = dict(valid=True, accepted=False)
        self.assertEqual(
            interruptions.disposition({"status": "submitted"}, valid, neutral=False),
            "preserve-failure",
        )
        self.assertEqual(
            interruptions.disposition({"status": "timeout"}, valid, neutral=False),
            "preserve-timeout",
        )
        for status in ("timeout", "submitted"):
            self.assertEqual(
                interruptions.disposition(
                    {"status": status}, valid, neutral=True, passed=False
                ),
                "terminal-control",
            )
        self.assertEqual(
            interruptions.disposition({"status": "submitted"}, valid, neutral=True),
            "await-independent-review",
        )

    def test_bounded_metadata_probes_only(self):
        self.assertEqual(
            [interruptions.availability("external-service", n)[1] for n in range(5)],
            [30, 120, 600, 1800, 1800],
        )
        for key in (
            "capacity",
            "billing",
            "controller",
            "environment",
            "telemetry",
            "unknown",
        ):
            self.assertIsNone(interruptions.availability(key)[1])
        with self.assertRaises(ValueError):
            interruptions.availability("external-service", True)

    def test_frozen_scientific_contract(self):
        new = conditions()
        old = deepcopy(new)
        old.pop("recovery")
        for name in resumption.ADDITIONS:
            del old["instruments"][name]
        with patch("campaigns.resumption.mirrored") as read:
            resumption.compare(self.db, old, new)
            self.assertEqual(read.call_count, len(resumption.ADDITIONS))
            for key, value in (
                ("reasoning", "medium"),
                ("model", "alternative"),
                ("access", "paid"),
                ("guide", "other"),
                ("minutes", [15, 30, 90]),
                ("image", "changed"),
                ("delegation", True),
                ("service_identity", "d" * 64),
                ("capacity_confirmation", "direct-recheck/1"),
                ("recovery", "altered"),
                ("service", "altered"),
                ("terminal_action", "changed"),
            ):
                with self.subTest(key=key), self.assertRaises(ValueError):
                    resumption.compare(self.db, old, dict(new, **{key: value}))
            for name in (
                "execution/provider.py",
                "campaigns/judge.py",
                "trials/session.py",
                "execution/subscription.py",
                "trials/grading.py",
                "other.py",
            ):
                changed = deepcopy(new)
                changed["instruments"][name] = "x"
                with self.subTest(path=name), self.assertRaises(ValueError):
                    resumption.compare(self.db, old, changed)
        with self.assertRaises((ValueError, FileNotFoundError)):
            resumption.compare(self.db, old, new)

    def test_mirror_only_preclaim_refuses_retirement(self):
        auth = self.case.read
        interruptions.unclaimed(self.db, auth)
        self.db.replica.pin("seal", fingerprint([auth, "permission"]), self.case.reg)
        with self.assertRaisesRegex(ValueError, "conflicting"):
            interruptions.unclaimed(self.db, auth)
        with self.assertRaises((FileNotFoundError, ValueError)):
            approved(self.db, auth, None)
        self.db.pin("seal", fingerprint([auth, "permission"]), self.case.reg)
        approved(self.db, auth, None)

    def test_orphans_block_active_approval(self):
        auth = self.case.read
        approved(self.db, auth, None)
        for namespace, label in (
            ("receipt", ["raw"]),
            ("receipt", ["step", 1]),
            ("seal", ["assessment"]),
            ("seal", ["incident"]),
            ("seal", ["reading"]),
            ("seal", ["card"]),
        ):
            reference = fingerprint([auth, *label])
            self.db.replica.pin(namespace, reference, self.case.reg)
            with (
                self.subTest(label=label),
                self.assertRaisesRegex(ValueError, "already dispatched"),
            ):
                approved(self.db, auth, None)
            # Discard this one injected fault in the isolated temporary replica.
            (self.db.replica.root / "refs" / namespace / reference).unlink()
