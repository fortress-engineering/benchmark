"""Offline instrument checks. Standard and product channels accept controls only."""

from campaigns.archive import fingerprint
from . import require
from . import assurance as qa
from .observations import flag, ids, cost

# One independently keyed challenge, including misses, per trial. These are
# observable consequences of a rule, not conformance verdicts from a detector.
WITNESSES = {
    "STD-ID-001": "entity",
    "ARCH-REALIZATION-001": "edge",
    "ARCH-SEMANTIC-001": "blocked_effect",
    "BEHAVIOR-FLOW-001": "location",
    "BEHAVIOR-REALIZATION-001": "mismatch",
    "BEHAVIOR-BYPASS-001": "bypass",
    "PROGRAM-DOMAIN-001": "violation",
    "PROGRAM-STATE-001": "transition",
    "PROGRAM-EFFECT-001": "function",
    "PROGRAM-INFOFLOW-001": "prohibited_sink",
    "PROGRAM-ENVIRONMENT-001": "continuation",
    "PROGRAM-RETRY-001": "durable_effects",
    "PROGRAM-RECOVERY-001": "state",
    "ARCH-OWNERSHIP-001": "first_owner",
    "TEST-TRACEABILITY-001": "killed_mutant",
    "TEST-BOUNDARY-001": "first_location",
    "REPO-MODULE-001": "first_placement",
    "REPO-REFERENCE-001": "consumer",
    "SOURCE-PROFILE-001": "support_claim",
    "SOURCE-ARTIFACT-001": "first_site",
    "CONTRACT-COHERENCY-001": "incompatibility",
}


def rule(item, t, r):
    key = item["id"]
    if key == "ARCH-DEPENDENCY-001":
        return dict(
            unrelated_owners=len(ids(r["modified"]) - ids(t["owners"])),
            accepted=flag(r["accepted"]),
        )
    if key == "REPO-DOCS-001":
        require(t["facts"] == r["facts"], "documentation scope")
        return dict(
            manual_minutes=sum(cost(v) for v in r["minutes"]),
            accepted=flag(r["accepted"]),
        )
    field = WITNESSES[key]
    require(t[field] is not None, "missing independent witness")
    same = fingerprint(t[field]) == fingerprint(r[field])
    if key == "PROGRAM-RETRY-001":
        require(ids(t[field]) and isinstance(r[field], list), "effect ledger")
        same = sorted(t[field]) == sorted(r[field])
    if key == "SOURCE-PROFILE-001":
        require(
            t[field] == "unsupported"
            and r[field] in ("supported", "unsupported", "unknown"),
            "support population",
        )
        same = r[field] != "supported"
    m = item["measures"][0]
    return {
        m["numerator"]: int(same if m["prefer"] == "higher" else not same),
        m["denominator"]: 1,
    }


def product(key, t, r):
    if key == "F01":
        trial = qa.migration(t["original"], t["intended"], r)
        automatic = int(trial["status"] == "automatic")
        supported = flag(t["supported"])
        return dict(
            targets=1,
            supported=supported,
            automatic=automatic,
            supported_automatic=automatic * supported,
        ), trial
    if key == "F02":
        records = {}
        for x in r["points"]:
            point = (x["stage"], x["when"], bool(flag(x["conflict"])))
            require(point not in records, "duplicate recovery trial")
            records[point] = (x["image"], x["external"], x["status"], x["rerun"])
        trial = qa.interruptions(t["stages"], t["original"], t["intended"], records)
        return dict(safe=trial["safe"], interruptions=len(records)), trial
    if key == "F03":
        trial = qa.snapshot(t, r)
        return dict(differences=len(trial["differences"]), queries=len(r)), trial
    if key == "F04":
        trial = qa.progress(t["before"], r["forecast"], r["after"])
        hits = len(trial["hit"])
        return dict(
            true_positive=hits,
            actual=hits + len(trial["missed"]),
            predicted=hits + len(trial["unnecessary"]),
        ), trial
    if key == "F05":
        good = flag(t["good"])
        verdict = r["verdict"]
        require(
            verdict in {"PASS", "FAIL", "UNKNOWN", "UNSUPPORTED"},
            "certification verdict",
        )
        fg = int(verdict == "PASS" and not good)
        return dict(
            false_good=fg,
            false_bad=int(verdict == "FAIL" and good),
            unknown=int(verdict in {"UNKNOWN", "UNSUPPORTED"}),
            eligible=1,
            bad=1 - good,
            good=good,
        ), dict(blocked=bool(fg))
    if key == "F06":
        proposed = ids(r["proposals"])
        trial = qa.diagnose(
            t["traces"], r["predicted"], proposed, t["output"], t["bounded"]
        )
        causes = (
            sum(v[-1] == t["output"] for v in t["traces"].values())
            if flag(t["bounded"])
            else None
        )
        return dict(
            exact=trial["exact"],
            decidable=trial["decidable"],
            feasible=len(trial["feasible"]),
            proposed=len(proposed),
            found=len(trial["feasible"]),
            causes=causes,
        ), trial
    if key == "F13":
        require(cost(r["forecast_at"]) < cost(r["trial_at"]), "late blocker forecast")
        expected = ids(t["blockers"])
        predicted = ids(r["predicted"])
        return dict(
            found=len(expected & predicted),
            blockers=len(expected),
            predicted=len(predicted),
            interventions=len(ids(r["interventions"])),
            targets=1,
        ), dict(blocked=bool(expected - predicted))
    if key.startswith("R"):
        return field(key, t, r), {}
    # Require every comparison field even for adverse outcomes.
    fields = qa.CONTRACTS[key].split()
    require(all(k in r and k in t for k in fields), "incomplete native matrix")
    same = {k: fingerprint(t[k]) == fingerprint(r[k]) for k in fields}
    passed = int(all(same.values()))
    detail = dict(different=[k for k, v in same.items() if not v], blocked=not passed)
    if key == "F07":
        return dict(applicable=1, passed=passed), detail
    if key == "F08":
        stale = flag(t["stale"])
        return dict(
            labeled=1,
            correct=int(same["classification"]),
            stale=stale,
            caught=stale * flag(r["stale"]),
        ), detail
    if key == "F09":
        return dict(pairs=1, matched=passed), detail
    if key == "F10":
        return dict(pinned=1, correct=passed), detail
    if key == "F11":
        return dict(
            histories=1,
            compatible=passed,
            requests=len(ids(r["completed"])),
            seconds=r["seconds"],
        ), detail
    if key == "F12":
        return dict(
            states=passed,
            **{
                k: r[k]
                for k in ("seconds", "cpu_seconds", "io_bytes", "retained_bytes")
            },
        ), detail
    if key == "F14":
        recurrence = flag(t["recurrence"])
        return dict(
            events=1,
            tracked=int(same["incident"]),
            recurrences=recurrence,
            detected=recurrence * flag(r["recurrence"]),
        ), detail
    if key == "F15":
        return dict(
            platforms=1, correct=passed, seconds=r["seconds"], verified=passed
        ), detail
    raise ValueError("unknown qualification objective")


def field(key, t, r):
    if key in ("R03", "R06"):
        require(t["consent"] is True and r["consent"] is True, "consent")
    if key == "R01":
        resolved = flag(r["verified"]) and cost(r["finished"]) <= cost(t["deadline"])
        return dict(
            issues=1,
            impact=t["impact"],
            resolved_impact=t["impact"] if resolved else 0,
            absolute_error=abs(cost(t["effort"]) - cost(r["forecast"])),
        )
    if key == "R02":
        required = ids(t["required"])
        changes = ids(r["changes"])
        return dict(
            required=len(required),
            present=len(required & changes),
            changes=len(changes),
            unwanted=len(changes - required),
            restores=int(t["preimage"] == r["restored"]),
            seconds=r["seconds"],
        )
    if key == "R03":
        require(
            t["accessibility"] == r["accessibility"]
            and t["experience"] == r["experience"],
            "stratum",
        )
        return dict(
            tasks=1,
            unaided=flag(r["completed"]) * (1 - flag(r["assisted"])),
            critical=len(ids(r["critical"])),
            access_failures=len(ids(r["access_failures"])),
            seconds=r["seconds"],
            transfers=flag(r["transferred"]),
        )
    if key == "R04":
        return dict(
            cases=1,
            no_op=int(t["bytes"] == r["no_op"]),
            commits=1,
            intended=int(t["after"] == r["after"] and t["comments"] == r["comments"]),
            graphs=1,
            exact=int(fingerprint(t["trace"]) == fingerprint(r["trace"])),
        )
    if key == "R05":
        require(
            t["language"] == r["language"] and t["version"] == r["version"], "toolchain"
        )
        return dict(
            eligible=1,
            packaged=flag(r["packaged"]),
            passed=int(
                all(r[k] is True for k in ("abi", "bootstrap", "upstream", "consumers"))
            ),
            build_seconds=sum(cost(v) for v in r["builds"]),
            builds=len(r["builds"]),
        )
    enrolled = ids(t["enrolled"])
    retained = ids(r["retained"])
    require(retained <= enrolled and t["workload"] == r["workload"], "rollout cohort")
    return dict(
        enrolled=len(enrolled),
        retained=len(retained),
        deployments=len(ids(r["deployments"])),
        escapes=len(ids(r["escapes"])),
        minutes=sum(cost(v) for v in r["minutes"]),
        contributions=len(r["minutes"]),
        recovery_minutes=sum(cost(v) for v in r["recoveries"]),
        incidents=len(r["recoveries"]),
    )
