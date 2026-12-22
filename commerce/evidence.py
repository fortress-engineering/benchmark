"""Replay Large receipts. Shared capacity and review gates live in research.evidence."""

import json
from pathlib import Path
import sys
from .build import ARMS, check, digest, inventory, ROOT
from .scale import portfolio, responsibilities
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
    b = repo / "large" / arm
    anchor = read(b / "build.json")
    for name in ("large", "restored/large"):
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

    # Existing network-only observations can carry forward only on identical inputs
    # and outputs. The orders module has its own Moderate evidence.
    prior = repo / "build1" / arm
    record = read(prior / "build.json")
    check(files == inventory(prior / "source/network"), "network drift")
    check(
        {"network/" + k: v for k, v in files.items()}
        == {k: v for k, v in record["files"].items() if k.startswith("network/")},
        "network manifest",
    )
    for product in ("network", "network.exe"):
        check(
            digest(prior / product)
            == record["products"][product]
            == anchor["products"][product],
            (arm, product),
        )
    retail = read(repo / "retail.json")["scales"]["moderate"]["arms"][arm]
    orders = {
        k.removeprefix("orders/"): v["sha256"]
        for k, v in anchor["files"].items()
        if k.startswith("orders/")
    }
    check(
        len(files) + len(orders) == len(anchor["files"])
        and fingerprint(orders) == retail["source"]
        and anchor["products"]["orders.exe"] == retail["binary"],
        (arm, "Moderate orders"),
    )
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
    pins = {a: digest(repo / "large" / a / "network.exe") for a in ARMS}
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


def cutover(repo, arm, transfers="transfer2", exports="large"):
    base = repo / transfers / arm
    rows = read(base / "results.json")
    build = digest(repo / exports / arm / "build.json")
    expected = dict.fromkeys(
        ("ID", "Customer", "SKU", "Units", "Total", "paid", "returned"),
        "shipment mismatch",
    )
    expected.update(
        tax="invalid certificate",
        unmatched="unmatched build",
        failed="rejected journal row 8 (conflict)",
        open="legacy warranty",
        approved="legacy warranty",
        replaced="legacy warranty",
        interrupted="merchant exit status 73",
        collision="entitlement mismatch",
        unrecognized="unknown interruption",
    )
    success = {"first": "concurrent", "second": "concurrent"}
    for fault, code in (("before", 73), ("prepared", 74), ("after", 75)):
        expected[fault] = f"merchant exit status {code}"
        expected[fault + "-tamper"] = "unsealed certificate"
        expected[fault + "-fork"] = "custody conflict custody.json"
        success[fault + "-retry"] = success[fault + "-again"] = fault
    check(set(rows) == expected.keys() | success.keys(), (arm, "cutover probes"))
    for name, row in rows.items():
        cert = read(base / (name + ".json"))
        pin = "0" * 64 if name == "unmatched" else build
        check(cert["Arm"] == arm and cert["Build"] == pin, (arm, name, "build"))
        seal = fingerprint(cert)
        if name.endswith("-tamper"):
            check(seal != row["seal"], (arm, name, "tamper"))
            seal = rows[name.removesuffix("-tamper")]["seal"]
        check(row["seal"] == seal, (arm, name, "seal"))
        if name in success:
            home = base / success[name]
            proof = home / "custody.json"
            custody = read(proof)
            check(
                custody["Certificate"] == cert
                and custody["Seal"] == seal
                and digest(proof)
                == row["result"]
                == (home / "applied.sha256").read_text(),
                (arm, name, "receipt"),
            )
        else:
            check(row["result"] == expected[name], (arm, name, "rejection"))
    for file in ("custody.json", "merchant.json", "applied.sha256"):
        check(not (base / "unrecognized" / file).exists(), (arm, file))


def replay(repo):
    study = dict(
        identity="network/1",
        arms={a: census(repo / "large" / a, repo / "routes2" / a) for a in ARMS},
        responsibilities=responsibilities(),
    )
    check(read(repo / "recomputed.json") == study, "Large census")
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
        cutover(repo, a)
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
    scale = read(repo / "scale.json")
    margins = scale["margins"]["1.5"]
    check(
        scale["truth"] == fingerprint(reference)
        and margins == dict.fromkeys(("R", "L", "T", "H"), True)
        and all(
            scale["stress"][k] >= 1.5 * scale["history"]["moderate"][k] for k in margins
        ),
        "growth",
    )
    return result


if __name__ == "__main__":
    record = replay(Path(sys.argv[1]).absolute())
    with Path(sys.argv[2]).open("xb") as f:
        f.write(canonical(record))
    print(fingerprint(record))
