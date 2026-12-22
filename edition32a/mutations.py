"""Run offline source-mutation controls on isolated trusted 3.2A exports."""

import json
import os
import platform
import re
import subprocess
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import build
import model
import peer
import receipts


DEST = build.ROOT.parent / ".private" / "edition32a" / "mutations"
FLAGS = ["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-o", "../pilot.exe", "."]

# The same command stream and both independent oracles apply to every binary.
SALE = dict(Op="import", ID="S", Units=3, Total=101)
GRANT = dict(Op="grant", ID="S", Key="A", Units=1)
PROBES = {
    "unknown": dict(Op="other"),
    "invalid-import": dict(SALE, Total=0),
    "sale": SALE,
    "duplicate": SALE,
    "invalid-grant": dict(GRANT, Key=""),
    "missing-order": dict(GRANT, ID="absent"),
    "shortage": dict(GRANT, Units=4),
    "small-sale": dict(SALE, ID="tiny", Total=1),
    "dust": dict(GRANT, ID="tiny"),
    "missing-payment": dict(Op="send", Key="A"),
    "missing-reversal": dict(Op="reverse", Key="A"),
    "first": GRANT,
    "key-conflict": dict(GRANT, Units=2),
    "pending-reversal": dict(Op="reverse", Key="A"),
    "allocation": dict(GRANT, Key="B", Units=2),
    "unmatched": dict(Op="reconcile", Key="A"),
    "disputed": dict(Op="send", Key="A", Fault="mismatch"),
    "deferred": dict(Op="send", Key="A", Fault="offline"),
    "lost": dict(Op="send", Key="A", Fault="lost", Version=1),
    "posting": dict(Op="reconcile", Key="A"),
    "closure": dict(Op="close"),
    "second-post": dict(Op="send", Key="B"),
    "reversal": dict(Op="reverse", Key="A"),
    "repeat": GRANT,
    "legacy": dict(Op="close", Version=1),
    "final": dict(Op="report"),
}

# Match by enclosing Go function and exact return value, never the shared wire.
DIAGNOSTICS = {
    "unknown": ("apply|Execute", "unknown", "invalid"),
    "invalid-import": ("importOrder|Import|register", "invalid", "duplicate"),
    "duplicate": ("importOrder|Import|register", "duplicate", "conflict"),
    "invalid-grant": ("grant|Grant", "invalid", "missing"),
    "missing-order": ("grant|Grant", "missing", "invalid"),
    "shortage": ("grant|Grant|allocate", "shortage", "dust"),
    "dust": ("grant|Grant|allocate", "dust", "shortage"),
    "missing-payment": ("updateCredit|Post|settle", "missing", "unmatched"),
    "key-conflict": ("grant|Grant", "conflict", "duplicate"),
    "pending-reversal": ("updateCredit|reverse|Reverse", "conflict", "missing"),
    "unmatched": ("settle|confirmation", "unmatched", "deferred"),
    "disputed": ("settle|confirmation", "disputed", "unmatched"),
    "deferred": ("settle|confirmation", "deferred", "disputed"),
}

# Replace the difference of cumulative floors by an independently rounded grant.
ALLOCATION = {
    "conventional_go": ("amount := after - before", "amount := o.Total * units / o.Units"),
    "hexagonal": ("order.Total*next/order.Units - order.Total*order.Granted/order.Units",
                  "order.Total*units/order.Units"),
    "clean": ("order.allocation(next) - order.allocation(order.Granted)",
              "order.allocation(units)"),
    "domain_driven": ("s.Total*after/s.Units - s.Total*s.Quarantined/s.Units",
                      "s.Total*units/s.Units"),
}


def interventions(arm):
    yield "unchanged", "valid", None, None, None
    owner = "b" if arm == "domain_driven" else "l"
    close = f"{owner}.Closed[{owner}.Period] = {owner}.Net"
    # Preserve the period being closed in a local before advancing the clock.
    advance = f"{owner}.Period++"
    yield ("advance-first", "valid", None, close + "\n" + advance,
           f"prior := {owner}.Period\n{advance}\n{owner}.Closed[prior] = {owner}.Net")
    for name, (functions, original, replacement) in DIAGNOSTICS.items():
        yield name, "diagnostic", functions, f'"{original}"', f'"{replacement}"'

    before, after = ALLOCATION[arm]
    if arm == "conventional_go":
        # Replace the whole calculation so no locals are left unused.
        before = ("before := o.Total * o.Granted / o.Units\n"
                  "after := o.Total * (o.Granted + units) / o.Units\n" + before)
    yield "allocation", "critical", None, before, after
    for name, op, wrong in [("posting", "+=", "-="), ("reversal", "-=", "+=")]:
        yield name, "critical", None, f"{owner}.Net {op}", f"{owner}.Net {wrong}"
    yield "closure", "critical", None, close, close.replace(".Period]", ".Period+1]")


def mutate(src, functions, before, after):
    if before is None:
        return None
    hits = []
    for path in sorted(src.rglob("*.go")):
        if path.relative_to(src).parts[0] == "wire":
            continue
        lines = path.read_bytes().decode().splitlines(keepends=True)
        func = None
        for index, line in enumerate(lines):
            definition = re.match(r"func (?:\([^)]*\) )?(\w+)\(", line)
            if definition:
                func = definition[1]
            if functions and not re.fullmatch(functions, func or ""):
                continue
            indent = line[:len(line) - len(line.lstrip("\t"))]
            joiner = ("\r\n" if line.endswith("\r\n") else "\n") + indent
            old, new = [x.replace("\n", joiner) for x in (before, after)]
            if old.splitlines()[0] not in line:
                continue
            end = index + len(old.splitlines())
            chunk = "".join(lines[index:end])
            if chunk.count(old) == 1:
                hits.append((path, func, lines, index, end, chunk, old, new))
    build.check(len(hits) == 1, (before, functions, len(hits)))
    path, func, lines, index, end, chunk, old, new = hits[0]
    replacement = chunk.replace(old, new)
    lines[index:end] = [replacement]
    path.write_bytes("".join(lines).encode())
    return dict(file=path.relative_to(src).as_posix(), function=func, line=index+1,
                before=chunk.rstrip(), after=replacement.rstrip(), sha256=build.digest(path))


def classify(name, family, expected, actual):
    differences = [label for label, a, b in zip(PROBES, expected, actual, strict=True) if a != b]
    if family == "valid":
        return "accepted" if not differences else "false_rejection"
    if not differences:
        return "survived"
    if differences[0] != name:
        return "unexpected_difference"
    index = list(PROBES).index(name)
    (want, call), (seen, observed) = expected[index], actual[index]
    if family == "diagnostic":
        # The shared missing-key path also rejects reverse in conventional_go.
        for label, (view, bank), (out, action) in zip(PROBES, expected, actual, strict=True):
            if (view, bank) == (out, action):
                continue
            _, old, new = DIAGNOSTICS[name]
            if view["Code"] != old or action != bank or out != dict(view, Code=new):
                return "unexpected_difference"
    else:
        if name == "allocation":
            effect = want["Credits"]["B"]["Amount"] != seen["Credits"]["B"]["Amount"]
        elif name == "closure":
            effect = want["Closed"] != seen["Closed"]
        else:
            effect = want["Net"] != seen["Net"]
        if not effect or call != observed or seen["Code"] != "ok":
            return "unexpected_difference"
    return "killed"


def run_arm(arm, expected, tmp, env):
    results = []
    baseline = None
    for name, family, functions, before, after in interventions(arm):
        start = time.perf_counter()
        base = tmp / arm / name
        src = base / "source"
        files = build.export(arm, src)
        if baseline is None:
            baseline = files
        build.check(files == baseline, "source drift")
        site = mutate(src, functions, before, after)
        subprocess.run(FLAGS, cwd=src, env=env, check=True, timeout=300)
        compiled = time.perf_counter()
        exe = base / "pilot.exe"
        with peer.Driver(exe, base / "merchant") as driver:
            actual = [driver.step(c) for c in PROBES.values()]
        outcome = classify(name, family, expected, actual)
        differences = {k: row for k, row, want in zip(PROBES, actual, expected, strict=True)
                       if row != want}
        results.append(dict(name=name, family=family, site=site, binary=build.digest(exe),
                            outcome=outcome, observed_differences=differences,
                            export_and_build_s=compiled-start, elapsed_s=time.perf_counter()-start))
        print(arm, name, outcome, flush=True)
    summary = {}
    for family in ("valid", "diagnostic", "critical"):
        rows = [row for row in results if row["family"] == family]
        passed = "accepted" if family == "valid" else "killed"
        summary[family] = dict(total=len(rows), **{passed:sum(row["outcome"] == passed for row in rows)})
    return dict(files=baseline, results=results, summary=summary)


def main():
    start = time.perf_counter()
    DEST.mkdir(exist_ok=True, parents=True)
    seq = list(PROBES.values())
    expected = model.evaluate(seq)
    build.check(expected == receipts.evaluate(seq), "oracles disagree")
    with tempfile.TemporaryDirectory(dir=DEST) as folder:
        tmp = Path(folder)
        env = dict(os.environ, GOPROXY="off", GOWORK="off", GOTOOLCHAIN="go1.25.0",
                   GOCACHE=str(tmp/"cache"), CGO_ENABLED="0", GOMAXPROCS="3")
        go = subprocess.check_output(["go", "version"], text=True, env=env).strip()
        build.check(go == "go version go1.25.0 windows/amd64", go)
        with ThreadPoolExecutor(2) as pool:
            arms = dict(zip(build.ARMS, pool.map(
                lambda arm: run_arm(arm, expected, tmp, env), build.ARMS), strict=True))
    passed = all(row["outcome"] in ("killed", "accepted")
                 for data in arms.values() for row in data["results"])
    report = dict(go=go, command=FLAGS, python=platform.python_version(), arms=arms,
                  harness={f: build.digest(build.ROOT/f) for f in
                           ("mutations.py", "build.py", "peer.py", "model.py", "receipts.py", "contract.md")},
                  commands=PROBES, expected=dict(zip(PROBES, expected, strict=True)),
                  oracles_agree=True, elapsed_s=time.perf_counter()-start, passed=passed)
    (DEST/"results.json").write_text(json.dumps(report, indent=2)+"\n", encoding="utf-8")
    build.check(passed, "mutation controls failed")


if __name__ == "__main__":
    main()
