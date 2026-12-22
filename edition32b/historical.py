"""Verify legacy custody, replay unchanged commercial dependency and cut controls."""

from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
import json
import shutil
import sys
from campaigns.archive import fingerprint, canonical
from edition3.review import exercised
from edition3.qualification import inventory
from edition31.mutations import observe
from edition32a.evidence import audit
from .build import ARMS, check, digest


def replay(build, pilot, out):
    out.mkdir(parents=True)
    historical = audit(pilot)
    legacy = pilot / "legacy/legacy-replay"
    info = json.loads((legacy / "legacy.json").read_bytes())
    enterprise = info["scales"]["enterprise"]
    changes = json.loads((legacy / "enterprise-cuts.json").read_bytes())
    check(fingerprint(changes) == enterprise["interventions"], "historical cuts drift")

    def one(arm):
        row = enterprise["arms"][arm]
        src = build / arm / "source/orders"
        exe = build / arm / "orders.exe"
        rec = json.loads((build / arm / "build.json").read_bytes())
        check(digest(exe) == rec["products"][exe.name], "binary")
        check(fingerprint(inventory(src)) == row["source"], "identity")
        folder = out / arm
        shutil.copytree(src, folder / "source")
        activity = exercised(
            folder, legacy / "enterprise.jsonl", enterprise["commands"], arm, 3
        )
        check(fingerprint(activity) == row["coverage"], "coverage drift")
        for label, case in changes.items():
            replies = observe(exe, case["commands"])
            check(
                canonical(replies) == canonical(case["replies"])
                and fingerprint(replies) == row["propagation"][label],
                label,
            )
        check(
            fingerprint(observe(exe, info["pilot_commands"])) == row["pilot_trace"],
            "commercial cut",
        )
        print(arm, enterprise["commands"], len(changes), flush=True)
        return dict(
            source=row["source"],
            activity=activity,
            binary=digest(exe),
            cuts=row["propagation"],
        )

    with ThreadPoolExecutor(2) as pool:
        arms = dict(zip(ARMS, pool.map(one, ARMS), strict=True))
    report = dict(
        arms=arms,
        commands=enterprise["commands"],
        legacy=digest(legacy / "legacy.json"),
        pilot=fingerprint(historical),
        registry=info["registry"],
        archive=digest(pilot / "edition32a.zip"),
    )
    (out / "historical.json").write_bytes(canonical(report))


if __name__ == "__main__":
    replay(*(Path(arg).absolute() for arg in sys.argv[1:4]))
