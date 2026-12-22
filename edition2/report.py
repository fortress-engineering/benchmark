"""Local research bundle. Does not publish, include subject messages or alter evidence."""

import csv
import io
import json
import zipfile
from collections import Counter
from pathlib import Path

from campaigns.archive import Archive, canonical, fingerprint, identity
from edition2.checkpoints import require
from edition2.registry import registry
from edition2.inference import wilson


def flatten(rows):
    out = io.StringIO(newline="")
    writer = csv.DictWriter(
        out, fieldnames=sorted(set().union(*(row.keys() for row in rows)))
    )
    writer.writeheader()
    for row in rows:
        writer.writerow(
            {
                k: json.dumps(v, ensure_ascii=False, sort_keys=True)
                if isinstance(v, (dict, list))
                else v
                for k, v in row.items()
            }
        )
    return out.getvalue().encode("utf-8-sig")


def package(db, historical, census, repairs, revision):
    h = db.load(historical, "retrospective/2.1")
    trees = db.load(census, "recensus/2")
    sensitivity = db.load(repairs, "repair-replay/2")
    require(
        trees["population"] == sensitivity["population"] == h["population"],
        "mixed evidence",
    )
    for key in trees["trees"].values():
        db.load(key, "inventory/2")
    for r in sensitivity["reports"]:
        db.read(r["receipt"])
    require(
        {r["run"] for r in sensitivity["reports"]}
        == {
            r["id"]
            for r in h["series"]["original"]["rows"]
            if r["task"] == "diagnostics" and r["accepted"]
        },
        "repair coverage",
    )
    rows = []
    cells = []
    choices = []
    timeout = []
    for phase in ("original", "development", "modification", "calibration"):
        s = h["series"][phase]
        for key, c in s["cells"].items():
            selected = [r for r in s["rows"] if r["cell"] == key]
            valid = [r for r in selected if r["valid"]]
            require(
                len(valid) == c["valid"]
                and sum(r["accepted"] for r in valid) == c["accepted"],
                "cell drift",
            )
            cells.append(
                dict(
                    version=phase,
                    cell=key,
                    **c,
                    conditional95=wilson(c["accepted"], len(valid)),
                    observed_ids=[r["id"] for r in selected],
                    raw_seconds=[r["elapsed_ms"] / 1000 for r in valid],
                    raw_valid_outcomes=[r["outcome"] for r in valid],
                )
            )
            for stage, decisions in s["architecture"].get(key, {}).items():
                for name, detail in decisions.items():
                    observed = detail["cohorts"]["adherent"]
                    choices.append(
                        dict(
                            version=phase,
                            cell=key,
                            profile=c["profile"],
                            task=c["task"],
                            point=stage,
                            decision=name,
                            counts=observed["counts"],
                            classified=observed["classified"],
                            eligible=c["valid"],
                            conditional=observed["agreement"],
                            bits=observed["bits"],
                            ceiling=observed["ceiling"],
                            aligned_bits=observed["aligned_bits"],
                            useful_lower=detail["joint"][0],
                            useful_upper=detail["joint"][1],
                            kind=detail["kind"],
                            double_review=False,
                        )
                    )
        for r in s["rows"]:
            rows.append(dict(version=phase, **r))
            if "secondary" in r:
                item = r["secondary"]
                checks = item["checks"]
                timeout.append(
                    dict(
                        version=phase,
                        id=r["id"],
                        profile=r["profile"],
                        task=r["task"],
                        checkpoint_ms=item["checkpoint_ms"],
                        elapsed_ms=r["elapsed_ms"],
                        outcome=r["outcome"],
                        saved_checks=all(v["pass"] for v in checks.values())
                        if checks
                        else None,
                        failed_checks=sum(not v["pass"] for v in checks.values())
                        if checks
                        else None,
                        last=r["stop_stage"],
                        open_ms=r["outstanding_ms"],
                        malformed_ms=r["malformed_ms"],
                        local_passes=len(r["local_passes"]),
                        cause="undetermined",
                        receipt=r["evidence"],
                    )
                )
    public = dict(
        schema="historical-view/2.1",
        status="private exploratory",
        revision=revision,
        inputs=[historical, census, repairs],
        register=h["register"],
        population=h["population"],
        registry=fingerprint(registry()),
        counts=h["counts"],
        cells=cells,
        decisions=choices,
        timeouts=timeout,
        profiles=trees["profiles"],
        sensitivity=dict(Counter(r["status"] for r in sensitivity["reports"])),
        trees=len(trees["trees"]),
        missing_trees=trees["errors"],
        eligibility=h["eligibility"],
    )
    files = {
        "view.json": canonical(public),
        "measurements.json": canonical(registry()),
        "runs.json": canonical(rows),
        "cells.csv": flatten(cells),
        "convergence.csv": flatten(choices),
        "timeout-checkpoints.csv": flatten(timeout),
        "repairs.json": canonical(sensitivity),
        "retrospective.json": canonical(h),
        "inventory-index.json": canonical(trees),
        "inventories.json": canonical(
            {key: db.load(ref, "inventory/2") for key, ref in trees["trees"].items()}
        ),
    }
    template = Path(__file__).with_name("viewer.html").read_text(encoding="utf8")
    files["index.html"] = template.replace(
        "<!--DATA-->", canonical(public).decode().replace("<", "\\u003c")
    ).encode()
    files["SHA256.json"] = canonical({k: identity(v) for k, v in files.items()})
    return files


def save(files, directory):
    directory.mkdir(parents=True, exist_ok=True)
    with (directory / "Edition-2-explorer.html").open("xb") as f:
        f.write(files["index.html"])
    path = directory / "Edition-2-data.zip"
    with zipfile.ZipFile(path, "x", zipfile.ZIP_DEFLATED) as z:
        for name, data in files.items():
            z.writestr(zipfile.ZipInfo(name), data, compress_type=zipfile.ZIP_DEFLATED)
    with zipfile.ZipFile(path) as z:
        require(
            set(z.namelist()) == set(files)
            and all(z.read(k) == v for k, v in files.items()),
            "bundle",
        )


if __name__ == "__main__":
    import sys

    _, database, history, inventory, repairs, revision, destination = sys.argv
    save(
        package(Archive(database), history, inventory, repairs, revision),
        Path(destination),
    )
