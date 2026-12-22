"""Offline gate for private derivative release. No fresh model or product operation."""

import json
from pathlib import Path
from collections import Counter
from campaigns.archive import identity, fingerprint, Archive
from edition2.checkpoints import require
from edition2.registry import registry
from edition2.inference import wilson
from edition2.agreement import ratio


def shelves(first, second):
    """Read-only physical archive census. Establish device independence separately."""
    roots = [Path(r).resolve(strict=True) for r in (first, second)]
    require(roots[0] != roots[1], "identical directories")

    def members(root):
        found = set()
        for path in root.rglob("*"):
            require(not path.is_symlink() and not path.is_junction(), "link in archive")
            if path.is_file():
                found.add(path.relative_to(root))
        return found

    files = members(roots[0])
    require(files and files == members(roots[1]), "archive membership")
    checksum = {}
    size = 0
    for name in sorted(files):
        data = (roots[0] / name).read_bytes()
        require(data == (roots[1] / name).read_bytes(), "replica data")
        digest = identity(data)
        if name.parts[0] == "objects":
            require(digest == "".join(name.parts[1:]), "misaddressed content")
        checksum[name.as_posix()] = digest
        size += len(data)
    return dict(files=len(files), bytes=size, census=fingerprint(checksum))


def verify(study, trees, repairs):
    require(
        study["population"] == trees["population"] == repairs["population"],
        "mixed population",
    )
    series = study["series"]
    rows = [r for s in series.values() for r in s["rows"]]
    require(
        study["population"]
        == fingerprint(
            [
                r["evidence"]
                for k in ("original", "development", "modification", "calibration")
                for r in series[k]["rows"]
            ]
        ),
        "population digest",
    )
    require(len({r["id"] for r in rows}) == len(rows), "duplicated run")
    sums = Counter()
    by_cell = {}
    for label, group in series.items():
        for key, cell in group["cells"].items():
            all_rows = [r for r in group["rows"] if r["cell"] == key]
            valid = [r for r in all_rows if r["valid"]]
            good = [r for r in valid if r["accepted"]]
            require(
                cell["valid"] == len(valid) and cell["accepted"] == len(good),
                "cell counts",
            )
            times = [r["elapsed_ms"] for r in valid]
            require(
                cell["seconds_per_success"] == ratio(sum(times) / 1000, len(good)),
                "cost basis",
            )
            if any(r["partial"] for r in valid):
                require(
                    not any(x is not None for x in cell["tokens_per_success"].values()),
                    "partial claims",
                )
            by_cell[key] = dict(
                interval=wilson(len(good), len(valid)),
                version=label,
                included=[r["id"] for r in valid],
            )
            for r in all_rows:
                sums.update(r["observed"] or {})
                sums["runs"] += 1
                sums["criteria"] += r["judgments"]
                sums["turns"] += r["turns"]
                sums["candidates"] += len(r["candidates"])
                sums["valid"] += r["valid"]
                sums["partial"] += r["partial"]
                require(
                    sum(r["intervals"]) >= r["malformed_ms"] + r["outstanding_ms"],
                    "timing partitions",
                )
                if label != "calibration":
                    require(
                        r["baseline"] in trees["trees"]
                        or r["baseline"] in trees["errors"],
                        "unassessed tree",
                    )
                    if r["outcome"] == "timeout":
                        sums["timeouts"] += 1
                        checks = r["secondary"]["checks"]
                        sums["checkpoint_pass"] += bool(
                            checks and all(x["pass"] for x in checks.values())
                        )
    require(
        sums["runs"] == len(rows) and sums["turns"] == study["counts"]["turn"],
        "incomplete join",
    )
    return dict(
        schema="offline-check/2",
        registry=fingerprint(registry()),
        population=study["population"],
        counts=dict(sums),
        cells=by_cell,
        repair_status=dict(Counter(x["status"] for x in repairs["reports"])),
    )


def evidence(db, study_key, tree_key, repair_key):
    study = db.load(study_key, "retrospective/2.1")
    trees = db.load(tree_key, "recensus/2")
    repairs = db.load(repair_key, "repair-replay/2")
    return verify(study, trees, repairs)


if __name__ == "__main__":
    import sys

    print(
        json.dumps(
            evidence(Archive(sys.argv[1]), *sys.argv[2:])["counts"], sort_keys=True
        )
    )
