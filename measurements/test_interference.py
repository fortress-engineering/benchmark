"""Offline monitoring fixtures. No provider calls or real evidence."""

import tempfile
import unittest

from campaigns.archive import Archive, fingerprint
from trials import configuration, rehearse, verify
from trials.session import observations
from trials.test_trials import snapshot
from measurements.interference import assess, summarize


def metadata(used=34):
    return dict(
        limits=[
            dict(
                primary=dict(usedPercent=used, resetsAt=1440), spendControlReached=False
            )
        ],
        included=[dict(index=0, allowed=True, consistent=True)],
    )


def fixture(meta, *, status="submitted", visible=True, accepted=False, error=None):
    # Use the actual session reducer, with a deterministic monotonic clock.
    invalid = status == "invalid"
    events = [
        ("start", 0),
        ("opened", 3),
        ("preflight", 5),
        ("request_sent", 7),
        ("request_accepted", 11),
    ]
    if visible:
        events.append(("first_visible", 15))
    if status == "submitted":
        events.extend([("action", 890), ("controller", 891), ("submission", 892)])
    elif invalid:
        events.append(("interrupted", 34))
    else:
        events.append(("timeout", 903))
    end = events[-1][1]
    events.extend([("stop", end + 1), ("closed", end + 4)])
    events = [dict(event=name, ns=stamp) for name, stamp in events]
    for event in events:
        if event["event"] == "controller":
            event["parse"] = "ok"
    raw = dict(
        schema="trial-session/1",
        synthetic=False,
        metadata=meta,
        status=status,
        invalid="ProviderError" if invalid else None,
        incomplete=status != "submitted",
        tools=[],
        events=events,
        **observations(events, [], [], [], 900),
    )
    result = dict(
        schema="trial-result/1",
        receipt=fingerprint(raw),
        valid=not invalid and not error,
        accepted=accepted,
        graded=not error,
        evaluation_error=error,
        review_ns=55,
    )
    return raw, result


class Interference(unittest.TestCase):
    def test_actual_rehearsal_is_never_live(self):
        with tempfile.TemporaryDirectory() as root:
            db = Archive(root)
            cfg = configuration(db, snapshot(db), "Exercise", 15)
            result = verify(db, fingerprint(rehearse(db, cfg, ["bad action"])))
            row = assess(db.load(result["receipt"], "trial-session/1"), result)
        self.assertEqual(row["recommendation"], "pause")
        self.assertEqual(len(row["timing"]["turns"]), 2)
        self.assertEqual(summarize([row])["valid"], 0)
        self.assertEqual(summarize([row])["synthetic"], 1)

    def test_slow_and_censored_remain(self):
        slow = assess(*fixture(metadata(), visible=False))
        timed = assess(*fixture(metadata(), status="timeout"))
        prior = assess(*fixture(metadata(40), status="timeout", accepted=True))
        turn = slow["timing"]["turns"][0]
        self.assertIsNone(turn["visible_ns"])
        self.assertIsNone(turn["delivery_ns"])
        self.assertEqual(turn["response_ns"], 879)
        self.assertEqual(turn["completed_ns"], 883)
        self.assertEqual(timed["timing"]["bounded_ns"], 900)
        self.assertEqual(timed["timing"]["overrun_ns"], 1)
        summary = summarize([slow, timed, prior])
        self.assertEqual(summary["recommendation"], "continue")
        self.assertEqual(summary["signals"], {})
        self.assertEqual(summary["scored"], 3)
        self.assertEqual(summary["accepted"], 1)
        self.assertEqual(summary["timeouts"], 2)
        self.assertEqual(summary["completed_ns"]["values"], [883, None, None])
        self.assertEqual(summary["censored_ns"], [896, 896])
        self.assertEqual(summary["request_ns"]["values"], [883, 896, 896])

    def test_capacity_updates_and_resets(self):
        meta = metadata(94.5)
        meta["limits"].extend(
            [
                dict(metadata(0)["limits"][0], secondary=dict(usedPercent=95)),
                dict(metadata(3)["limits"][0], rateLimitReachedType="limit"),
            ]
        )
        row = assess(*fixture(meta, accepted=True))
        self.assertEqual(row["signals"], ["rate_limit", "reserve"])
        self.assertEqual(row["recommendation"], "pause")
        self.assertEqual(
            row["capacity"]["peak_used_percent"], dict(primary=94.5, secondary=95)
        )
        self.assertIsNone(row["capacity"]["samples"][1]["check"])
        self.assertEqual(summarize([row])["accepted"], 1)

    def test_ambiguous_capacity(self):
        check = metadata()["included"][0]
        bad = [
            None,
            [],
            [check, check],
            [dict(check, allowed=1)],
            [dict(check, consistent=False)],
            [dict(check, index=False)],
            [dict(check, index=-1)],
            [dict(check, index=1)],
        ]
        for value in bad:
            row = assess(*fixture(dict(metadata(), included=value)))
            self.assertIn("capacity_unconfirmed", row["signals"])
        for used in (-1, 101, "4", None, True):
            self.assertEqual(
                assess(*fixture(metadata(used)))["recommendation"], "pause"
            )

    def test_interruption_and_grade_error_are_separate(self):
        for failure, signal in [
            ("provider throttle", "throttle"),
            ("observable service drift", "service_drift"),
            ("provider interruption", "provider_interruption"),
            ("untrusted detail", "provider_incident"),
        ]:
            row = assess(*fixture(dict(metadata(), failure=failure), status="invalid"))
            self.assertIn(signal, row["signals"])
            self.assertIn("interrupted", row["signals"])
            self.assertNotIn("untrusted detail", str(row))
            self.assertEqual(row["timing"]["turns"][0]["censored_ns"], 27)
        grading = assess(*fixture(metadata(), error="ValueError"))
        self.assertEqual(grading["signals"], ["evaluation_error"])
        summary = summarize([None, row, grading])
        self.assertEqual(summary["invalid"], 2)
        self.assertEqual(summary["missing"], 1)
        self.assertEqual(summary["invalid_overhead_ns"], 38 + 896 + 110)
        self.assertEqual(summary["recommendation"], "pause")

    def test_failed_open_has_no_task_clock(self):
        raw, result = fixture({}, status="invalid")
        events = [raw["events"][0], *raw["events"][-3:]]
        raw.update(events=events, **observations(events, [], [], [], 900))
        row = assess(raw, dict(result, receipt=fingerprint(raw)))
        self.assertIsNone(row["timing"]["bounded_ns"])
        self.assertEqual(row["timing"]["request_ns"], 0)
        self.assertEqual(summarize([row])["invalid_overhead_ns"], 38 + 55)

    def test_interruption_after_reply_is_not_censored(self):
        raw, result = fixture(metadata(), status="invalid")
        events = raw["events"]
        events.insert(-3, dict(event="action", ns=28))
        raw.update(**observations(events, [], [], [], 900))
        row = assess(raw, dict(result, receipt=fingerprint(raw)))
        turn = row["timing"]["turns"][0]
        self.assertEqual(turn["completed_ns"], 21)
        self.assertIsNone(turn["censored_ns"])

    def test_reject_swaps_duplicates_and_bad_clock(self):
        raw, result = fixture(metadata())
        row = assess(raw, result)
        with self.assertRaises(ValueError):
            summarize([row, row])
        raw["components_ns"]["setup"] += 1
        with self.assertRaisesRegex(ValueError, "unmatched"):
            assess(raw, result)
        with self.assertRaisesRegex(ValueError, "clock"):
            assess(raw, dict(result, receipt=fingerprint(raw)))
        self.assertEqual(summarize([])["recommendation"], "pause")
