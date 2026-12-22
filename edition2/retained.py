"""Re-measure the archived trees with a new definition. No execution of archived code."""

import subprocess
import tempfile
from pathlib import Path
from campaigns.archive import Archive
from edition2.inventory import compilers, census, describe
from edition2.checkpoints import require


def inventory(db, derived, study, programs):
    profiles = {}
    revisions = {}
    errors = {}
    baseline = {}
    for label, s in study["series"].items():
        if label == "calibration":
            continue
        for r in s["rows"]:
            if r["task"] != "diagnostics":
                profile = r["profile"]
                require(
                    baseline.setdefault(profile, r["baseline"]) == r["baseline"],
                    "baseline drift",
                )
            for key in (
                [r["baseline"]]
                + [a["source"] for a in r["candidates"]]
                + ([r["secondary"]["source"]] if "secondary" in r else [])
            ):
                if key in revisions or key in errors:
                    continue
                with tempfile.TemporaryDirectory() as temp:
                    dest = Path(temp) / "tree"
                    files = db.snapshot(key, dest)
                    roles = {
                        p: (
                            "testing"
                            if p.endswith("_test.go")
                            else "production"
                            if p.endswith(".go")
                            else "documentation"
                            if p.endswith(".md")
                            else "configuration",
                            "authored",
                        )
                        for p in files
                    }
                    try:
                        info = census(dest, roles, programs)
                    except (ValueError, subprocess.CalledProcessError) as error:
                        errors[key] = type(error).__name__
                        continue
                    revisions[key] = derived.save(info)
    for profile, key in baseline.items():
        inventory = derived.load(revisions[key], "inventory/2")
        controls = study["controls"]["results"][profile]
        require(controls["evidence"]["clean"]["source"] == key, "control source")
        profiles[profile] = dict(
            source=key,
            roles=inventory["roles"],
            listing_bytes=inventory["listing_bytes"],
            content_bytes=inventory["content_bytes"],
            paths=inventory["path_chars"],
            production_paths=describe(
                len(k)
                for k, v in inventory["files"].items()
                if v["role"] == "production"
            ),
            complexity=inventory["complexity"],
            mean_hops=inventory["naming"]["mean_tree_distance"],
            counts={
                k: sum(
                    f["analysis"][k]
                    for f in inventory["files"].values()
                    if f["role"] == "production"
                )
                for k in ("CommentBytes", "Logical", "Executable")
            },
            metrics=controls["responsibilities"]["metrics"],
        )
    return dict(
        schema="recensus/2",
        population=study["population"],
        profiles=profiles,
        trees=revisions,
        errors=errors,
    )


if __name__ == "__main__":
    import sys

    db, derived = map(Archive, sys.argv[1:3])
    with tempfile.TemporaryDirectory() as tmp:
        print(
            derived.save(
                inventory(
                    db,
                    derived,
                    derived.load(sys.argv[3], "retrospective/2.1"),
                    compilers(Path(tmp)),
                )
            )
        )
