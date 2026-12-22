"""3.2A scope. No release or execution entrypoint."""

from .build import check

# Role, minimum independent evidence, retail observation. A reviewer may credit
# semantically equivalent routes. Function names alone are not causal evidence.
RESPONSIBILITIES = {
    "eligibility": ("shipped order and frozen price", "boundaries"),
    "quarantine": ("grant consumes inventory even after reversal", "retail"),
    "allocation": ("cumulative shares conserve original cents", "split-0"),
    "identity": ("same key replay versus conflicting order", "collision"),
    "disbursement": ("at most one peer effect per key", "retry"),
    "reconciliation": ("pending after lost confirmation", "cut-before-1"),
    "posting": ("exactly once after confirmation", "cut-after-1"),
    "close": ("period remains unchanged", "cut-after-2"),
    "reversal": ("later money adjustment preserves quarantine", "cut-before-3"),
    "projection": ("both query versions share state", "migrate"),
}
# Planned session minutes. Each block has four arms on three requalified tiers.
FAMILIES = {"onboarding": 15, "feature": 30, "diagnosis": 30, "restructure": 60}
PLAN = {
    "A": list(FAMILIES.values()),
    "B": list(FAMILIES.values()) * 3,
    "D": [30, 60] * 4,
    "C": [30] * 4 + [15] * 3 + [60],
}


def scope(registry):
    check(len(registry) == 68, "registry coverage")
    waves = {
        k: dict(slots=len(v) * 12, hours=sum(v) * 12 // 60) for k, v in PLAN.items()
    }
    check(sum(w["slots"] for w in waves.values()) == 384, "population")
    check(sum(w["hours"] for w in waves.values()) == 225, "clock")
    status = dict(
        E05="requires D",
        E06="census only",
        E07="controlled routes only",
        E09="seeded controls",
        E10="scripted edits",
        A02="discovery controls",
        A05="no crossover",
        A09="offline tools only",
        X03="causal controls",
        X04="scripted edits",
    )
    for k in ("A01", "A04", "A06", "X01"):
        status[k] = "requires C"
    return dict(
        identity="3.2A/settlement/1",
        authorized_slots=0,
        planning=waves,
        responsibilities=RESPONSIBILITIES,
        instruments={
            k: dict(
                definition=v["definition"],
                status=status.get(k, "excluded" if "-" in k else "unobserved"),
            )
            for k, v in registry.items()
        },
    )


def discovery(trace):
    """Can the probe spot a missing link in a plausible answer to a retry question?

    The public exercise asks for attribution of the credit, who talks to the
    bank, why a close can differ, and evidence of what persists. Synthetic
    good and bad answers come from different observed commands.
    """
    rows = trace["traces"]["anchor"]

    def facts(records):
        evidence = set()
        for r in records:
            observed = r["observed"]
            view = observed[-1]
            if r["command"]["Op"] == "grant" and any(
                loc.lower().endswith(":grant") for loc in r["route"]
            ):
                evidence.add("allocation")
            if (
                len(observed) == 2
                and observed[0]["Verb"] == "reconcile"
                and any("bank.go:" in loc for loc in r["route"])
            ):
                evidence.add("peer lookup")
                if view["Net"] == 272 and view["Credits"]["a"]["Posted"] == 2:
                    evidence.add("local recognition")
            if view["Net"] == 0 and view["Closed"].get("2") == 272:
                evidence.add("closed versus current")
        return evidence

    key = {"allocation", "peer lookup", "local recognition", "closed versus current"}
    complete = facts([rows[1], rows[6], rows[9]])
    # A plausible wrong route cites the repeated send instead of reconciliation.
    misplaced = facts([rows[1], rows[7], rows[9]])
    alternate = facts([rows[9], rows[6], rows[1], rows[-1]])
    check(
        complete == alternate == key
        and key - misplaced == {"peer lookup", "local recognition"},
        "discovery instrument",
    )
    return dict(key=sorted(key), missed=sorted(key - misplaced), alternate=True)
