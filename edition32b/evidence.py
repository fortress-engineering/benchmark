"""Replay offline receipts. All inputs are private research records."""

import json
from pathlib import Path
import sys
from .build import ARMS, check, digest, inventory, ROOT
from .scale import portfolio
from .limits import witnesses
from .properties import population
from .collisions import history
from .recovery import scenarios
from .mutations import sites, edges, core
from .cases import histories
from .study import census
from campaigns.archive import canonical, fingerprint


def read(p):
    return json.loads(p.read_bytes())


def builds(repo, arm):
    b = repo / "build1" / arm
    anchor = read(b / "build.json")
    for name in ("build1", "build2"):
        target = repo / name / arm
        record = read(target / "build.json")
        check(
            record["files"] == anchor["files"] == inventory(target / "source"), "source"
        )
        check(record["source"] == fingerprint(record["files"]), "projection")
        products = {
            k: digest(target / k)
            for k in ("network", "network.exe", "orders", "orders.exe")
        }
        check(products == anchor["products"] == record["products"], "rebuild")
        for module in ("network", "orders"):
            events = [
                json.loads(x)
                for x in (target / (module + "-test.jsonl")).read_bytes().splitlines()
            ]
            check(
                any(e["Action"] == "pass" for e in events)
                and not any(e["Action"] == "fail" for e in events),
                module,
            )
    files = inventory(ROOT / arm)
    files.update({"wire/" + k: v for k, v in inventory(ROOT / "wire").items()})
    check(files == inventory(b / "source/network"), "source drift")
    return anchor


def events(raw):
    races = 0
    for line in raw.splitlines():
        e = json.loads(line)
        if "expected_exit" in e:
            r = e["result"]
            check(r["exit"] == e["expected_exit"], "exit")
            if r["exit"] == 0:
                check(
                    [json.loads(x) for x in r["stdout"].splitlines()] == e["expected"],
                    "process",
                )
        if "order" in e:
            workers = e["results"]
            check(all(r["exit"] == 0 for r in workers), "worker")
            if e["order"] == "race":
                check(
                    min(r["finish"] for r in workers)
                    > max(r["start"] for r in workers),
                    "overlap",
                )
                check(len({r["pid"] for r in workers}) == len(workers), "writers")
                races += 1
            codes = [json.loads(r["stdout"])["Code"] for r in workers]
            if e["allowed"]:
                check(codes in e["allowed"], "serial order")
            else:
                check(sorted(codes) == ["ok"] * 4 + ["shortage"] * 6, "contended stock")
        if "snapshot" in e:
            check(e["expected_format"] == e["format"], "format")
            if e["expected_revision"] is not None:
                check(e["expected_revision"] == e["revision"], "revision")
    return races


def recover(repo):
    required = {
        (arm, bank, n)
        for arm in ARMS
        for bank in ("register", "journal")
        for n, _, _ in scenarios()
    }
    commands = races = 0
    pins = {a: digest(repo / "build1" / a / "network.exe") for a in ARMS}
    for part in ("rc1", "rc2"):
        report = read(repo / part / "report.json")
        check(
            report["suite_sha256"] == digest(ROOT / "recovery.py"), "recovery version"
        )
        for row in report["results"]:
            arm = row["arm"]
            k = (arm, row["bank"], row["scenario"])
            required.remove(k)
            path = (repo / part).joinpath(*k) / "events.jsonl"
            check(row["passed"] and row["events_sha256"] == digest(path), k)
            check(report["executable_sha256"][arm] == pins[arm], arm)
            races += events(path.read_bytes())
            commands += row["commands"]
    check(not required, "missing restarts")
    return dict(commands=commands, races=races)


def mutations(repo, arm):
    groups = dict(histories())
    groups["bounds"] = edges()
    results = {}
    for key, items in (("mut_final", sites), ("core1", core)):
        r = read(repo / key / arm / "report.json")
        check(set(r) == {x[1] for x in items(arm)}, "seed set")
        for family, name, path, _, _, group in items(arm):
            data = r[name]
            expected = history(groups[group])
            changed = next(
                (
                    i
                    for i, (x, y) in enumerate(
                        zip(expected, data["observed"], strict=True)
                    )
                    if x != y
                ),
                None,
            )
            check(
                len(data["observed"]) == len(expected)
                and data["path"] == path
                and data["family"] == family,
                name,
            )
            check(
                (changed is None) == (family == "valid") and data["index"] == changed,
                name,
            )
            results[name] = changed
    return results


def reviews(repo, arm, expected):
    for kind in ("architecture", "integrity"):
        rec = read(repo / "reviews" / (kind + "-" + arm + ".json"))
        files = rec["files"]
        if arm == "closed":
            files = {k: v for k, v in files.items() if k.endswith((".go", "go.mod"))}
        check(
            set(files) == set(expected), (arm, "unreviewed", set(files) ^ set(expected))
        )
        for k, want in expected.items():
            f = files[k]
            check(
                f["sha256"] == want and f["role"].strip() and f["assessment"].strip(),
                (kind, k),
            )
        check(rec["profile"] and isinstance(rec["findings"], list), "assessment")


def replay(repo):
    reference = {k: [s, history(s)] for k, s in portfolio()}
    check(read(repo / "equal1/truth.json") == reference, "differential truth")
    laws = {str(i): list(population(i)) for i in range(12)}
    check(read(repo / "laws1/laws.json") == laws, "conservation")
    expected = [x for _, seq in reference.values() for x in seq]
    linux = read(repo / "linux1/report.json")
    result = dict(recovery=recover(repo), arms={})
    for a in ARMS:
        rec = builds(repo, a)
        for stage, cases in [("equal1", reference), ("laws1", laws)]:
            log = read(repo / stage / (a + ".json"))
            check(log["binary"] == rec["products"]["network.exe"], stage)
            check(log["rows"] == {k: v for k, (_, v) in cases.items()}, stage)
        platform = repo / "linux1" / (a + ".jsonl")
        row = linux["arms"][a]
        check(
            row["binary"] == rec["products"]["network"]
            and digest(platform) == row["history"],
            "Linux",
        )
        check(
            [json.loads(x) for x in platform.read_bytes().splitlines()] == expected,
            "platform divergence",
        )
        for name in ("limits1", "limits2"):
            evidence = read(repo / name / (a + ".json"))
            check(evidence["binary"] == rec["products"]["network.exe"], name)
            check(
                evidence["cases"] == {key: [seq, r, r] for key, seq, r in witnesses()},
                name,
            )
        stats = census(repo / "build1" / a, repo / "routes1" / a)
        reviews(
            repo,
            a,
            {
                k: v["sha256"]
                for k, v in rec["files"].items()
                if stats["roles"][k] == "production"
            },
        )
        check(len(read(repo / "transfer1" / a / "results.json")) == 32, "cutover")
        check(
            read(repo / "hist1/historical.json")["arms"][a]["binary"]
            == rec["products"]["orders.exe"],
            "legacy",
        )
        cap = read(repo / "cap1" / (a + ".json"))
        check(set(cap["manifest"]) == set(rec["files"]), a)
        changes = read(repo / "change1" / a / "report.json")
        check(
            [
                changes[k]["first"]
                for k in ("original", "local", "incomplete", "combined", "handoff")
            ]
            == [54, 72, 54, None, None],
            "sensitivity",
        )
        check(
            [
                changes[k]["observed"][1]["Code"]
                for k in ("handoff49", "handoff50", "combined49")
            ]
            == ["ok", "late", "late"],
            "claim",
        )
        result["arms"][a] = dict(
            source=rec["source"], products=rec["products"], mutants=mutations(repo, a)
        )
    reviews(
        repo,
        "closed",
        {
            k: v["sha256"]
            for k, v in inventory(ROOT).items()
            if k.startswith(("wire/", "cutover/")) and not k.endswith(".md")
        },
    )
    scale = read(repo / "scale.json")
    check(
        scale["truth"] == fingerprint(reference)
        and all(scale["margins"]["1.5"].values()),
        "growth",
    )
    return result


if __name__ == "__main__":
    record = replay(Path(sys.argv[1]).absolute())
    with Path(sys.argv[2]).open("xb") as f:
        f.write(canonical(record))
    print(fingerprint(record))
