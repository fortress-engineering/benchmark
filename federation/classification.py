"""Compare contract witnesses. Source volume never adds application scope."""

from campaigns.archive import fingerprint
from commerce.build import ARMS, check
from commerce.scale import responsibilities
from .qualification import read, write
from .scale import owners
from pathlib import Path
import sys


def ratios(numerator, denominator):
    return {
        str(m): {key: numerator[key] >= m * value for key, value in denominator.items()}
        for m in (1.25, 1.5, 2)
    }


def classify(network, enterprise, scope, records):
    existing = responsibilities()
    groups = owners()
    check(network["owners"] == existing, "network registry mismatch")
    check(not set(groups.values()) & set(existing.values()), "shared group")
    check(not set(existing) & set(groups), "operation overlap")
    suffix = {k[8:]: v for k, v in records.items() if k.startswith("network-")}
    check(fingerprint(suffix) == network["truth"], "missing inherited observations")
    additions = {k: v for k, v in records.items() if not k.startswith("network-")}
    check(
        fingerprint(additions) == scope["truth"] and not scope["missing"], "incomplete"
    )
    check(set(scope["coverage"]) == set(groups), "registry drift")
    strict = {
        k
        for k, (name, _, j) in scope["recovery"].items()
        if not k.endswith("/deferred") and records[name][1][j]["Rows"] is None
    }
    arrivals = set(scope["premature"])
    correlated = set(scope["policy"])
    h = len(strict | arrivals)
    direct = scope["direct"]
    extra = scope["observed"]
    core = dict(extra, L=direct, H=h)
    check(
        all(edge.split(">")[0] in groups.values() for edge in scope["links"]),
        "inherited producer",
    )
    check(len(set(groups.values())) == core["R"], "group count")
    prior = network["composed"]
    combined = {k: n + network["stress"][k] for k, n in core.items()}
    adverse = dict(combined, H=len(strict) + network["stress"]["H"])
    changed = sum("/->" not in k for k in scope["transitions"])
    no_entries = dict(
        combined, T=changed + sum("/->" not in k for k in network["transitions"])
    )
    margins = ratios(combined, prior)
    check(all(margins["1.5"].values()), margins)
    check(set(enterprise["arms"]) == set(ARMS), "incomplete matrix")
    return dict(
        schema="scope-comparison/1",
        denominator=prior,
        network=network["stress"],
        group=core,
        combined=combined,
        margins=margins,
        two_way=dict(
            no_timing=ratios(adverse, prior),
            no_first_appearance=ratios(no_entries, prior),
            group_only=ratios(core, prior),
        ),
        interventions=dict(
            ordinary=len(strict),
            premature=len(arrivals),
            correlated=len(correlated),
            union=len(strict | arrivals | correlated),
        ),
        raw=extra,
        group_already_existing_states=changed,
        source_qualification=fingerprint(enterprise),
        network_definition=fingerprint(network),
        group_definition=fingerprint(scope),
    )


if __name__ == "__main__":
    root = Path(sys.argv[1])
    path = root / "accepted"
    scope = read(path / "scope.json")
    check(read(path / "replay.json")["scope"] == fingerprint(scope), "scope identity")
    write(
        root / "comparison.json",
        classify(
            read(root / "scale.json"),
            read(path / "replay.json"),
            scope,
            read(path / "truth.json"),
        ),
    )
