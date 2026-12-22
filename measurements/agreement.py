"""Predeclared decision opportunities. Missing reviews never count as matches."""

from collections import Counter
from itertools import combinations
from math import comb, log2

from campaigns.archive import fingerprint
from . import require

CAUSES = {
    "alias",
    "legitimate",
    "innovation",
    "ambiguity",
    "defect",
    "discretion",
    "weak_enforcement",
    "rigidity",
    "expressive_limit",
    "unresolved",
}
KINDS = {"prescribed", "framework", "discretionary", "unresolved"}


def ratio(num, den):
    return num / den if den else None


def distribution(labels, vocabulary=None, aligned=2):
    require(
        vocabulary is None or all(x is not None for x in vocabulary),
        "reserved missing label",
    )
    counts = Counter(x for x in labels if x is not None)
    n = counts.total()
    k = len(vocabulary) if vocabulary else None
    if vocabulary is not None:
        require(
            k and k == len(set(vocabulary)) and counts.keys() <= set(vocabulary),
            "vocabulary",
        )
    entropy = sum(c / n * log2(n / c) for c in counts.values()) if n else None
    ceiling = None
    if k and k > 1 and n:
        base, extra = divmod(n, k)
        ceiling = sum(
            multiplicity * (c / n) * log2(n / c)
            for c, multiplicity in ((base, k - extra), (base + 1, extra))
            if c
        ) / log2(k)
    # Exact expectation across all size-m subsets by hypergeometric marginal.
    m = aligned
    require(type(m) is int and m >= 2, "alignment")
    equal = (
        sum(
            comb(c, i) * comb(n - c, m - i) / comb(n, m) * i / m * log2(m / i)
            for c in counts.values()
            for i in range(1, m + 1)
        )
        if n >= m
        else None
    )
    return dict(
        counts=dict(counts),
        classified=n,
        missing=len(labels) - n,
        population=len(labels),
        bits=entropy,
        aligned_bits=equal,
        aligned_n=m,
        vocabulary_size=k,
        normalized=entropy / log2(k) if k and k > 1 and n else None,
        ceiling=ceiling,
        agreement=ratio(sum(comb(c, 2) for c in counts.values()), comb(n, 2)),
    )


def convergence(rows, vocabulary, kind, aligned=2):
    """One decision, task, checkpoint and treatment. Include every valid opportunity."""
    require(kind in KINDS and len({r["id"] for r in rows}) == len(rows), "opportunity")
    require(len({r["cell"] for r in rows}) <= 1, "mixed cells")
    require(
        all(
            type(r["accepted"]) is bool
            and (r["adherent"] is None or type(r["adherent"]) is bool)
            for r in rows
        ),
        "invalid disposition",
    )
    labels = {r["id"]: r["label"] for r in rows}
    good = [r for r in rows if r["accepted"] is True]
    useful = [r for r in good if r["adherent"] is True]
    lower = upper = 0
    for a, b in combinations(good, 2):
        if a["adherent"] is False or b["adherent"] is False:
            continue
        if None in (a["label"], b["label"]):
            upper += 1
        elif a["label"] == b["label"]:
            upper += 1
            lower += int(a["adherent"] is True and b["adherent"] is True)
    pairs = comb(len(rows), 2)
    cohorts = {
        name: dict(
            ids=[r["id"] for r in group],
            **distribution([r["label"] for r in group], vocabulary, aligned),
        )
        for name, group in [("all", rows), ("accepted", good), ("adherent", useful)]
    }
    return dict(
        kind=kind,
        labels=labels,
        cohorts=cohorts,
        pairs=pairs,
        matching_useful=lower,
        unresolved_pairs=upper - lower,
        joint=[ratio(lower, pairs), ratio(upper, pairs)],
    )


def adjudicate(opportunities, sheets, decisions, authors, reviewers):
    """Reviewers are authenticated externally. Preserve immutable original sheet hashes."""
    require(
        len(sheets) == 2 and len({s["reviewer"] for s in sheets}) == 2,
        "need two coders",
    )
    ids = {s["reviewer"] for s in sheets}
    require(
        ids <= set(reviewers) and not ids.intersection(authors) and all(ids),
        "independence",
    )
    for s in sheets:
        require(
            set(s["items"]) == set(opportunities)
            and s["panel"] == fingerprint(opportunities),
            "incomplete or changed panel",
        )
    output = {}
    for key, spec in opportunities.items():
        a, b = [s["items"][key] for s in sheets]
        for entry in [a, b] + ([decisions[key]] if key in decisions else []):
            require(
                entry["evidence"]
                and entry["source"] == spec["source"]
                and entry["cause"] in CAUSES
                and entry["kind"] == spec["kind"]
                and (
                    entry["label"] is None
                    or spec["choices"] is None
                    or entry["label"] in spec["choices"]
                ),
                "unbound classification",
            )
            require(
                entry["adherent"] is None or type(entry["adherent"]) is bool,
                "adherence",
            )
        conflict = any(a[k] != b[k] for k in ("label", "cause", "adherent", "graph"))
        selected = a if not conflict else decisions.get(key)
        if conflict and selected:
            require(
                selected["reviewer"] in set(reviewers) - ids - set(authors)
                and selected["reason"],
                "independent resolution",
            )
        if selected and selected["cause"] == "unresolved":
            selected = dict(selected, label=None, graph=None)
        output[key] = dict(disagreement=conflict, decision=selected)
    require(
        set(decisions) <= {k for k, v in output.items() if v["disagreement"]},
        "extra decision",
    )
    return dict(
        schema="review/2",
        original=list(map(fingerprint, sheets)),
        resolutions=fingerprint(decisions),
        records=output,
    )


def graph(left, right):
    """Traces of (subject, relation, object, transaction, effect), identities aligned by review."""

    def align(g):
        if g is None or not g["witness"]:
            return None
        names = g["roles"]
        if any(not names.get(node) for e in g["trace"] for node in (e[0], e[2])):
            return None
        return [
            (names[a], rel, names[b], tx, effect)
            for a, rel, b, tx, effect in g["trace"]
        ]

    x, y = align(left), align(right)
    if x is None or y is None:
        return dict(similarity=None, reason="unresolved alignment or witness")
    a, b = Counter(x), Counter(y)
    # Longest common subsequence retains multiplicity and order without assuming index alignment.
    dp = [0] * (len(y) + 1)
    for first in x:
        prev = dp
        dp = [0]
        for i, second in enumerate(y):
            dp.append(prev[i] + 1 if first == second else max(dp[-1], prev[i + 1]))
    return dict(
        similarity=ratio((a & b).total(), (a | b).total()),
        ordered=ratio(2 * dp[-1], len(x) + len(y)),
        identical_trace=x == y,
        removed=list((a - b).elements()),
        added=list((b - a).elements()),
        witnesses=[left["witness"], right["witness"]],
        aligned=[x, y],
    )
