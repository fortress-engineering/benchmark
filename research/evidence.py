"""Cross-application assurance. All inputs and results remain in restricted custody."""

from functools import lru_cache
from pathlib import Path
import json

from campaigns.archive import Archive, fingerprint
from commerce.build import ARMS, check, digest, inventory
from commerce.evidence import read
from trials import verify
from trials.workspace import commands

from retail.qualify import verify_source

ROOT = Path(__file__).resolve().parents[1]


def production():
    return {
        f.relative_to(ROOT).as_posix(): digest(f)
        for name in ("commerce", "retail", "federation")
        for f in (ROOT / name).rglob("*.go")
        if not f.name.endswith("_test.go") and f != ROOT / "commerce/probe.go"
    }


def reviewed(subjects, receipts, scope):
    for path, expected in subjects.items():
        entry = receipts[path]
        check(
            entry["sha256"] == expected
            and entry["role"].strip()
            and entry["assessment"].strip(),
            (path, scope),
        )


def reviews(root):
    """Reuse individual file findings only on exact reviewed bytes."""
    subjects = production()
    result = {}
    for scope in ("architecture", "integrity"):
        proofs = {}
        evidence = {}
        for file in sorted(root.glob(scope + "-*.json")):
            row = read(file)
            check(row["profile"] and isinstance(row["findings"], list), file)
            evidence[file.name] = digest(file)
            arm = file.stem.removeprefix(scope + "-")
            for name, item in row["files"].items():
                if arm in ARMS:
                    module, relative = name.split("/", 1)
                    check(module in {"orders", "network"}, "legacy path")
                    sub = "commerce" if module == "network" else "retail/moderate"
                    name = f"{sub}/{arm}/{relative}"
                if name in subjects and subjects[name] == item["sha256"]:
                    proofs[name] = item
        reviewed(subjects, proofs, scope)
        result[scope] = evidence
    check(
        set(result["architecture"].values()).isdisjoint(result["integrity"].values()),
        "duplicate review",
    )
    return dict(files=len(subjects), inputs=fingerprint(subjects), reports=result)


def channel(db, file, expected):
    item = read(file)
    manifest = item["manifest"]
    check(
        manifest == db.snapshot(item["source"]) and fingerprint(manifest) == expected,
        "unexpected export",
    )
    cfg = db.load(item["configuration"], "trial-config/1")
    check(
        cfg["limits"] == item["limits"] and cfg["source"] == item["source"], "capacity"
    )
    r = verify(db, item["result"])
    raw = db.load(r["receipt"], "trial-session/1")
    check(
        r["accepted"]
        and r["valid"]
        and raw["synthetic"]
        and raw["configuration"] == item["configuration"]
        and raw["source"] == item["source"],
        "rehearsal",
    )
    check(all(not t.get("error") for t in raw["tools"]), "tool failure")
    workers = raw["processes"]
    check(
        [w["command"] for w in workers]
        == [
            c
            for op in ("test", "build", "vet", "format")
            for c in commands(manifest, op)
        ],
        "commands",
    )
    check(
        all(
            w["exit"] == 0
            and w["reason"] is None
            and w["source"] == item["source"]
            and w["cpu_ns"] > 0
            and w["peak_bytes"] > 0
            for w in workers
        ),
        "worker",
    )
    return dict(
        result=item["result"],
        source=item["source"],
        limits=item["limits"],
        elapsed_ns=raw["timing"]["elapsed_ns"],
        images=sorted({p["image"] for p in workers}),
    )


def treatments(root):
    retail = read(root / "retail.json")
    check(retail == read(root / "restored/retail.json"), "retail replay")
    db = Archive(root / "channel/store")
    # Read each content address once per offline pass over the frozen archive.
    db.read = lru_cache(maxsize=16384)(db.read)
    data = {}
    for scale in ("small", "moderate", "large", "enterprise"):
        data[scale] = {}
        for arm in ARMS:
            file = root / "channel" / scale / (arm + ".json")
            if scale in retail["scales"]:
                expected = retail["scales"][scale]["arms"][arm]["source"]
                verify_source(read(file)["manifest"], scale, arm)
            else:
                sub = Path("final" if scale == "enterprise" else "large") / arm
                src = root / sub
                report = read(src / "build.json")
                manifest = {k: v["sha256"] for k, v in report["files"].items()}
                expected = fingerprint(manifest)
                for base in (src, root / "restored" / sub):
                    rebuilt = read(base / "build.json")
                    check(
                        rebuilt["source"]
                        == report["source"]
                        == fingerprint(report["files"])
                        and inventory(base / "source")
                        == rebuilt["files"]
                        == report["files"],
                        "rebuild manifest",
                    )
                    check(
                        report["products"]
                        == rebuilt["products"]
                        == {
                            k: digest(base / k)
                            for k in ("network", "orders", "network.exe", "orders.exe")
                        },
                        "Go rebuild",
                    )
                    for module in ("network", "orders"):
                        records = [
                            json.loads(line)
                            for line in (base / (module + "-test.jsonl"))
                            .read_bytes()
                            .splitlines()
                        ]
                        check(
                            any(
                                e["Action"] == "pass" and e.get("Test") for e in records
                            )
                            and not any(e["Action"] == "fail" for e in records),
                            "native tests",
                        )
            data[scale][arm] = channel(db, file, expected)
    check(
        len({tuple(arm["images"]) for arms in data.values() for arm in arms.values()})
        == 1
        and len(data["small"][ARMS[0]]["images"]) == 1,
        "heterogeneous toolchain",
    )
    return data


def verify_all(root, cache, history):
    """Independently recompute the four-scale evidence from restricted inputs."""
    from tempfile import TemporaryDirectory
    from commerce import evidence, scale
    from federation import evidence as group, guards, qualification
    from federation.build import project
    from federation.classification import classify
    from research.reconstruct import reconstruct

    root = root.resolve(strict=True)
    result = dict(schema="application-assurance/1", review=reviews(root / "reviews"))
    with TemporaryDirectory(dir=root) as temp:
        work = Path(temp)
        scale.assess(history, root / "equal1/truth.json", work / "scope.json")
        network = read(root / "scale.json")
        check(network == read(work / "scope.json"), "scale drift")
        for arm in ARMS:
            files = project(arm, work / arm, cache)
            check(
                files == read(root / "final" / arm / "build.json")["files"],
                "projection drift",
            )
            evidence.cutover(root, arm, "composed", "final")
    for name, replay in [("commerce", evidence.replay), ("federation", group.replay)]:
        fresh = replay(root)
        check(fresh == read(root / (name + "-verification.json")), name)
        result[name] = fingerprint(fresh)
    guards.qualify(root / "final", root / "priority", True)
    path = root / "accepted"
    report = qualification.attest(root / "final", path)
    check(report == read(path / "replay.json"), "transcript mismatch")
    comparison = classify(
        network, report, read(path / "scope.json"), read(path / "truth.json")
    )
    check(comparison == read(root / "comparison.json"), "classification drift")
    result["comparison"] = comparison
    result["treatments"] = treatments(root)
    result["reconstruction"] = fingerprint(reconstruct(root))
    return result


if __name__ == "__main__":
    import argparse
    from campaigns.archive import canonical

    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("root", "cache", "history", "output"):
        parser.add_argument(key, type=Path)
    args = parser.parse_args()
    data = verify_all(args.root, args.cache, args.history)
    if args.output.exists():
        check(args.output.read_bytes() == canonical(data), "evidence drift")
    else:
        with args.output.open("xb") as stream:
            stream.write(canonical(data))
    print(fingerprint(data))
