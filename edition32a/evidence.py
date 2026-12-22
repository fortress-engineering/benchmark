"""Replay the offline admission gates and seal a self-contained private evidence bundle."""

import hashlib
import json
from pathlib import Path
import sys
import tempfile
from zipfile import ZipFile, ZIP_DEFLATED

from .build import ARMS, ROOT, check, digest
from .study import discovery, scope
from .qualification import portfolio, score, truth


def read(path):
    return json.loads(path.read_bytes())


def identity(data):
    return hashlib.sha256(data).hexdigest()


def audit(root, sources=ROOT):
    old = root / "legacy" / "legacy-replay"
    plan = scope(read(old / "registry.json"))
    prior = read(old / "legacy.json")
    check(prior["growth"]["small to enterprise"]["passes"], "alias")
    check(
        digest(sources / "contract.md")
        == "2d294f676e3c961a7a6045e581db064850da5bee41e6b5dd16281103232864ca",
        "changed contract",
    )
    check(
        set(read(root / "independent.json")["arms"]) == set(ARMS), "independent replay"
    )
    check(
        set(prior["scales"]) == {"small", "moderate", "large", "enterprise"},
        "scale omission",
    )
    reviews = [read(root / f"{k}.json") for k in ("architecture", "integrity")]
    names = {
        p.relative_to(sources).as_posix()
        for arm in (*ARMS, "wire")
        for p in (sources / arm).rglob("*")
        if p.is_file()
    }
    for review in reviews:
        check(set(review) == names, "unreviewed path")
        for name, row in review.items():
            check(
                row["verdict"] == "pass"
                and row["sha256"] == digest(sources / name)
                and row["rationale"].strip(),
                name,
            )
    changes = read(root / "changes.json")
    mutations = read(root / "mutations" / "results.json")
    check(changes["script"] == digest(sources / "changes.py"), "change provenance")
    for path, h in mutations["harness"].items():
        check(digest(sources / path) == h, path)
    control = read(root / "controls3" / "controls.json")
    check(
        control == read(root / "controls2" / "controls.json"), "control reproducibility"
    )
    cohorts = list(prior["scales"].values())
    check(
        sum(s["commands"] * len(s["arms"]) for s in cohorts) == 134896,
        "legacy observations",
    )
    check(
        sum(s["sessions"] * len(s["arms"]) for s in cohorts) == 11756,
        "legacy histories",
    )
    check(
        sum(len(a["passed"]) for s in cohorts for a in s["arms"].values()) == 136,
        "native tests",
    )
    check(
        sum(len(a["propagation"]) for s in cohorts for a in s["arms"].values()) == 220,
        "counterfactuals",
    )
    summary = {}
    for arm in ARMS:
        builds = [read(root / f"build{n}" / arm / "build.json") for n in (2, 3)]
        files = builds[0]["files"]
        check(
            set(files)
            == {
                k[len(arm) + 1 :] if k.startswith(arm + "/") else k
                for k in names
                if k.startswith((arm + "/", "wire/"))
            },
            "export closure",
        )
        for name, info in files.items():
            check(
                info["sha256"]
                == digest(
                    sources / name if name.startswith("wire/") else sources / arm / name
                ),
                name,
            )
        check(
            all(
                builds[0][field] == builds[1][field]
                for field in ("files", "dependencies", "windows", "linux")
            ),
            "cold rebuild",
        )
        for scale in prior["scales"].values():
            a = scale["arms"][arm]
            check(
                a["same_windows_build"] and a["order"]["Status"] == "shipped",
                "source cut",
            )
        witness = read(root / "sense2" / arm / "witness.json")
        check(
            witness == read(root / "sense1" / arm / "witness.json"), "traversal drift"
        )
        expected = {name: seq for name, seq in portfolio()}
        linux = []
        for seq in expected.values():
            for view, call in truth(seq):
                if call:
                    linux.append(dict(Verb=call[0], Key=call[1], Amount=call[2]))
                linux.append(view)
        check(
            linux
            == [
                json.loads(line)
                for line in (root / "linux1" / (arm + ".jsonl"))
                .read_bytes()
                .splitlines()
            ],
            "linux transcript",
        )
        all_logs = []
        for n in (1, 2):
            for provider in ("json", "db"):
                logs = read(root / f"check{n}" / arm / (provider + ".json"))
                check(
                    len(logs) == 39
                    and all(
                        name in logs for _, name in plan["responsibilities"].values()
                    ),
                    "incomplete",
                )
                for name, seq in expected.items():
                    rows = logs[name]
                    check([c for c, r in rows] == seq, "substitution")
                    score(
                        name,
                        seq,
                        [(v, tuple(call) if call else None) for _, (v, call) in rows],
                    )
                sale = logs["retail"][0][0]
                check(
                    all(sale[k] == a["order"][k] for k in ("ID", "Units", "Total")),
                    "wrong order",
                )
                race = logs.pop("race")
                check(
                    sorted(r[0]["Code"] for _, r in race[1:3]) == ["ok", "shortage"],
                    "race",
                )
                all_logs.append(logs)
        check(all(v == all_logs[0] for v in all_logs), "provider or rebuild mismatch")
        seeds = mutations["arms"][arm]
        check(
            files == seeds["files"] == changes["arms"][arm]["original"],
            "reference identity",
        )
        for family, count, minimum in [
            ("valid", 2, 1),
            ("critical", 4, 1),
            ("diagnostic", 13, 0.9),
        ]:
            outcomes = [r["outcome"] for r in seeds["results"] if r["family"] == family]
            check(
                len(outcomes) == count
                and outcomes.count("accepted" if family == "valid" else "killed")
                >= minimum * count,
                family,
            )
        full = read(root / "full" / (arm + ".json"))
        fixtures = list(mutations["commands"])
        check(
            set(full["histories"]) == {c["name"] for c in seeds["results"]},
            "full controls",
        )
        for c in seeds["results"]:
            actual = full["histories"][c["name"]]
            delta = {
                k: v
                for k, v in zip(fixtures, actual, strict=True)
                if v != mutations["expected"][k]
            }
            check(
                delta == c["observed_differences"]
                and bool(delta) == (c["family"] != "valid"),
                "repeat",
            )
        for provider in ("db", "json"):
            for winner in ("red", "blue"):
                rows = full["schedules"][provider + "-" + winner]
                check(list(rows[-1][1][0]["Credits"]) == [winner], "missing schedule")
                score(
                    "scheduled",
                    [c for c, r in rows],
                    [(v, call) for c, (v, call) in rows],
                )
        runs = changes["arms"][arm]["runs"]
        stages = {}
        for name, r in runs.items():
            check(r["passed"] == (r["omission"] is None), name)
            if r["passed"]:
                p = r["patch"]
                stages[name] = dict(
                    files=len(p["files"]),
                    sites=sum(len(f["sites"]) for f in p["files"].values()),
                    added=p["added"],
                    removed=p["removed"],
                )
            else:
                row = r["rows"][-1]
                check(len(r["rows"]) > 8 and row["actual"] != row["expected"], name)
        check(
            stages["cap"]["sites"] == 1
            and stages["holds"]["sites"] > 1
            and stages["later"]["sites"] > 0,
            "sensitivity",
        )
        own = [v for k, v in witness["counts"].items() if not k.startswith("wire/")]
        summary[arm] = dict(
            files=len(own),
            changes=stages,
            omissions=len(runs) - len(stages),
            discovery=discovery(witness),
            mutation=seeds["summary"],
            profile={
                k: sum(x.get(k, 0) for x in own)
                for k in ("bytes", "functions", "types", "statements")
            },
            common=witness["counts"]["wire/host.go"],
        )
    check(sum(x["omissions"] for x in summary.values()) == 24, "omission coverage")
    return dict(plan=plan, arms=summary, legacy=prior["growth"], live=False)


def restore(blob, pin, location):
    check(digest(blob) == pin, "changed bundle")
    location.mkdir()
    with ZipFile(blob) as z:
        hashes = json.loads(z.read("manifest.json"))
        check(
            len(z.namelist()) == len(hashes) + 1
            and set(z.namelist()) == set(hashes) | {"manifest.json"},
            "entries",
        )
        for name, h in hashes.items():
            path = location / name
            check(path.resolve().is_relative_to(location.resolve()), "unsafe entry")
            path.parent.mkdir(parents=True, exist_ok=True)
            with path.open("xb") as f:
                f.write(z.read(name))
            check(digest(path) == h, "restored bytes")
    return hashes


def seal(root, output):
    result = audit(root)
    old = "legacy/legacy-replay/"
    paths = [
        "usage.json",
        "architecture.json",
        "integrity.json",
        "changes.json",
        "mutations/results.json",
        "independent.json",
        "independent.py",
        "supplement.py",
        old + "registry.json",
        old + "legacy.json",
        "controls2/controls.json",
        "controls3/controls.json",
    ]
    for arm in ARMS:
        for n in (1, 2):
            paths.extend([f"check{n}/{arm}/{p}.json" for p in ("db", "json")])
            paths.extend(
                [f"sense{n}/{arm}/witness.json", f"build{n + 1}/{arm}/build.json"]
            )
        paths.append(f"full/{arm}.json")
        paths.append(f"linux1/{arm}.jsonl")
    data = {name: (root / name).read_bytes() for name in paths}
    data.update(
        {
            "edition32a/" + p.relative_to(ROOT).as_posix(): p.read_bytes()
            for p in ROOT.rglob("*")
            if p.is_file() and "__pycache__" not in p.parts
        }
    )
    data["decision.json"] = json.dumps(result, indent=2).encode()
    hashes = {k: identity(v) for k, v in data.items()}
    with ZipFile(output, "x", compression=ZIP_DEFLATED) as z:
        for name, content in data.items():
            z.writestr(name, content)
        z.writestr("manifest.json", json.dumps(hashes, sort_keys=True))
    pin = digest(output)
    with tempfile.TemporaryDirectory(dir=root) as tmp:
        tmp = Path(tmp)
        restore(output, pin, tmp / "restore")
        check(
            audit(tmp / "restore", tmp / "restore" / "edition32a") == result,
            "replay divergence",
        )
        raw = bytearray(output.read_bytes())
        raw[len(raw) // 2] ^= 1
        bad = tmp / "changed.zip"
        bad.write_bytes(raw)
        try:
            restore(bad, pin, tmp / "bad")
        except ValueError as e:
            check(str(e) == "changed bundle", "wrong failure")
        else:
            raise ValueError("tamper accepted")
    print(pin, len(hashes), output.stat().st_size)


if __name__ == "__main__":
    seal(*(Path(s).absolute() for s in sys.argv[1:]))
