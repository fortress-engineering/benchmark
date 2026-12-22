"""Offline maintenance sensitivity controls on disposable 3.2A exports.

Run python -B edition32a/changes.py from benchmark. All patches are specific
to these trusted references. No candidate evaluation or time-to-repair claims.
"""

from concurrent.futures import ThreadPoolExecutor
from difflib import SequenceMatcher, unified_diff
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time

import build
import peer

OUT = build.ROOT.parent / ".private" / "edition32a"
CAP = 9_000_000_000
LEDGER = {
    "conventional_go": "ledger.go",
    "hexagonal": "internal/settlement/ledger.go",
    "clean": "internal/ledger/ledger.go",
    "domain_driven": "returns/register.go",
}

# An edit has a semantic participant, path, unique anchor and replacement.
# Remove one participant at a time and rebuild, retaining all the others.
def feature(arm):
    ledger = LEDGER[arm]
    if arm == "conventional_go":
        yield "dispatch", ledger, 'case "send", "reconcile", "reverse":', (
            'case "hold", "release", "send", "reconcile", "reverse":'
        )
        yield "transition", ledger, 'if op == "reverse" {', '''if op == "hold" || op == "release" {
        if credit.Status != "pending" && credit.Status != "held" {
            return "conflict"
        }
        credit.Status = "pending"
        if op == "hold" {
            credit.Status = "held"
        }
    } else if op == "reverse" {'''
        yield "payment guard", ledger, 'if credit.Status != "pending" {', '''if credit.Status == "held" {
            return "blocked"
        }
        if credit.Status != "pending" {'''
    elif arm == "domain_driven":
        book = "settlement/book.go"
        yield "dispatch", "merchant.go", 'case "reverse":', '''case "hold", "release":
        return m.Payments.SetHold(c.Key, c.Op == "hold")
    case "reverse":'''
        yield "transition", book, "Cents, Posted, Reversed int", "Cents, Posted, Reversed int\nHeld bool"
        yield "projection", book, "// Periods start at one. The two posting dates fully determine payment status.", (
            "// A hold suspends an unposted obligation."
        )
        yield "projection", book, 'return "settled"', '''return "settled"
    case o.Held:
        return "held"'''
        yield "transition", book, "// Confirm returns", '''func (b *Book) SetHold(key string, hold bool) error {
    debt, exists := b.Obligations[key]
    if !exists {
        return errors.New("missing")
    }
    if debt.Posted != 0 {
        return errors.New("conflict")
    }
    debt.Held = hold
    b.Obligations[key] = debt
    return nil
}

// Confirm returns'''
        yield "payment guard", book, "if err := confirm", '''if debt.Held {
        return errors.New("blocked")
    }
    if err := confirm'''
    else:
        clean = arm == "clean"
        service = "internal/settlement/" + ("settlement.go" if clean else "service.go")
        held, pending = ("Held", "Pending") if clean else ("held", "pending")
        route = 'return book.SetHold(r.Key, r.Op == "hold")' if clean else 'return l.setHold(c.Key, c.Op == "hold")'
        yield "dispatch", service, 'case "reverse":', 'case "hold", "release":\n' + route + '\ncase "reverse":'
        # Both use credit.Status for storage and projection.
        yield "transition", ledger, "const (", f'const (\n{held} = "held"'
        anchor = "func (l *Ledger) " + ("Confirm" if clean else "reverse")
        method = "SetHold" if clean else "setHold"
        yield "transition", ledger, anchor, f'''func (l *Ledger) {method}(key string, hold bool) string {{
    credit, exists := l.Credits[key]
    if !exists {{
        return "missing"
    }}
    if credit.Status != {pending} && credit.Status != {held} {{
        return "conflict"
    }}
    credit.Status = {pending}
    if hold {{
        credit.Status = {held}
    }}
    l.Credits[key] = credit
    return "ok"
}}

''' + anchor
        label = "ledger.Held" if clean else "held"
        yield "payment guard", service, "if credit.Status != ", (
            f'if credit.Status == {label} {{\nreturn "blocked"\n}}\nif credit.Status != '
        )


def successor(arm):
    # Reject period close while any hold is open, even from older snapshots.
    if arm == "conventional_go":
        yield "close veto", LEDGER[arm], 'case "close":', '''case "close":
        for _, credit := range l.Credits {
            if credit.Status == "held" {
                return "blocked"
            }
        }'''
    elif arm == "domain_driven":
        yield "close veto", "settlement/book.go", "func (b *Book) Close() {", '''func (b *Book) Close() error {
    for _, debt := range b.Obligations {
        if debt.Held {
            return errors.New("blocked")
        }
    }'''
        yield "close veto", "settlement/book.go", "b.Period++", "b.Period++\nreturn nil"
        yield "return veto", "merchant.go", "m.Payments.Close()", "return m.Payments.Close()"
    else:
        clean = arm == "clean"
        method, held = ("Close", "Held") if clean else ("closePeriod", "held")
        service = "internal/settlement/" + ("settlement.go" if clean else "service.go")
        anchor = f"func (l *Ledger) {method}()"
        yield "close veto", LEDGER[arm], anchor + " {", anchor + ''' string {
    for _, credit := range l.Credits {
        if credit.Status == ''' + held + ''' {
            return "blocked"
        }
    }'''
        yield "close veto", LEDGER[arm], "l.Period++", 'l.Period++\nreturn "ok"'
        call = "book.Close()" if clean else "l.closePeriod()"
        yield "return veto", service, call + '\n\t\treturn "ok"', "return " + call



def challenge(edits, missing):
    # Keep declarations and method signatures so all incomplete edits compile.
    for role, path, anchor, replacement in edits:
        if role == missing:
            if role == "transition":
                for write in ('credit.Status = "held"', "credit.Status = held",
                              "credit.Status = Held", "debt.Held = hold"):
                    replacement = replacement.replace(write, "")
            elif role == "close veto":
                if "for _," in replacement:
                    replacement = replacement.split("for _,")[0].rstrip()
            else:
                continue
        yield role, path, anchor, replacement


def patch(src, edits, gofmt, env):
    before, after, roles = {}, {}, {}
    for role, path, anchor, replacement in edits:
        if path not in before:
            before[path] = after[path] = (src / path).read_text()
        build.check(after[path].count(anchor) == 1, (path, anchor))
        after[path] = after[path].replace(anchor, replacement)
        roles.setdefault(path, set()).add(role)
    files = {}
    for name, updated in after.items():
        path = src / name
        path.write_text(updated, newline="\n")
        subprocess.run([gofmt, "-w", path], check=True, env=env, timeout=15)
        old, new = before[name].splitlines(), path.read_text().splitlines()
        sites = []
        for tag, a, b, c, d in SequenceMatcher(None, old, new, autojunk=False).get_opcodes():
            if tag != "equal":
                sites.append(dict(before_line=a + 1, removed=b-a, after_line=c + 1, added=d-c))
        if sites:
            files[name] = dict(roles=sorted(roles[name]), sites=sites,
                               diff="\n".join(unified_diff(old, new, name, name, lineterm="")))
    blocks = [site for f in files.values() for site in f["sites"]]
    return dict(files=files, added=sum(s["added"] for s in blocks), removed=sum(s["removed"] for s in blocks))


def exercise(home, baseline, current, level, previous=None):
    """Literal expected snapshots and bank calls, with fresh and upgrade paths."""
    rows = []
    remaining, credits, closed = {}, {}, {}
    period, net = 1, 0

    def step(op, code="ok", call=None, **fields):
        command = dict(Op=op, **fields)
        legacy = fields.get("Version") == 1
        view = dict(Code=code, Period=period, Net=net, Remaining=remaining,
                    Closed=None if legacy else closed, Credits=None if legacy else credits)
        actual = driver.step(command)
        rows.append(dict(command=command, binary=driver.exe.name, actual=actual))
        if actual != (view, call):
            rows[-1]["expected"] = (view, call)
            return False
        return True

    def expect(*args, **kwargs):
        if not step(*args, **kwargs):
            raise Mismatch

    class Mismatch(Exception):
        pass

    grant = dict(ID="o", Key="a", Units=1)
    try:
        # All levels get this identical, unaffected journey.
        with peer.Driver(current, home / "control") as driver:
            remaining["o"] = 2
            expect("import", ID="o", Units=2, Total=99)
            remaining["o"] = 1
            credits["a"] = dict(ID="o", Units=1, Amount=49, Status="pending", Posted=0, Reversed=0)
            expect("grant", **grant)
            expect("send", "deferred", ("send", "a", 49, "lost"), Key="a", Fault="lost")
            driver.stop()
            net = 49
            credits["a"].update(Status="settled", Posted=1)
            expect("reconcile", call=("reconcile", "a", 49, "confirmed"), Key="a")
            closed["1"], period = 49, 2
            expect("close")
            net = 0
            credits["a"].update(Status="reversed", Reversed=2)
            expect("reverse", Key="a")
            expect("grant", **grant)
        remaining, credits, closed, period = {}, {}, {}, 1
        with peer.Driver(current, home / "local") as driver:
            remaining["boundary"] = 1
            expect("import", ID="boundary", Units=1, Total=CAP)
            if not level:
                remaining["above"] = 1
            expect("import", "invalid" if level else "ok", ID="above", Units=1, Total=CAP+1)
            expect("report")
        if level < 2:
            return rows
        # Upgrade through a real disk checkpoint with a previously lost transfer.
        remaining = {"o": 2}
        with peer.Driver(baseline, home / "upgrade") as driver:
            expect("import", ID="o", Units=2, Total=99)
            remaining["o"] = 1
            credits["a"] = dict(ID="o", Units=1, Amount=49, Status="pending", Posted=0, Reversed=0)
            expect("grant", **grant)
            expect("send", "deferred", ("send", "a", 49, "lost"), Key="a", Fault="lost")
            credits["b"] = dict(ID="o", Units=1, Amount=50, Status="pending", Posted=0, Reversed=0)
            remaining["o"] = 0
            expect("grant", ID="o", Key="b", Units=1)
        with peer.Driver(previous or current, home / "upgrade") as driver:
            expect("hold", "missing", Key="missing")
            expect("release", "missing", Key="missing")
            credits["a"]["Status"] = "held"
            expect("hold", Key="a", Version=1)
        with peer.Driver(current, home / "upgrade") as driver:
            expect("report")
            expect("grant", **grant)
            expect("grant", "conflict", Key="a", ID="o", Units=2)
            expect("hold", Key="a")
            expect("send", "blocked", Key="a")
            expect("reconcile", "blocked", Key="a")
            expect("reverse", "conflict", Key="a")
            if level == 3:
                expect("close", "blocked", Version=1)
                driver.stop()
                expect("report")
                credits["b"]["Status"] = "held"
                expect("hold", Key="b")
            else:
                closed["1"], period = 0, 2
                expect("close")
            credits["a"]["Status"] = "pending"
            expect("release", Key="a")
            expect("release", Key="a")
            if level == 3:
                expect("close", "blocked")
                credits["b"]["Status"] = "pending"
                expect("release", Key="b")
                closed["1"], period = 0, 2
                expect("close")
            credits["a"].update(Status="settled", Posted=2)
            net = 49
            expect("reconcile", call=("reconcile", "a", 49, "confirmed"), Key="a")
            expect("hold", "conflict", Key="a")
            expect("release", "conflict", Key="a")
            credits["a"].update(Status="reversed", Reversed=2)
            net = 0
            expect("reverse", Key="a")
            expect("hold", "conflict", Key="a")
            expect("release", "conflict", Key="a")
            credits["b"].update(Status="settled", Posted=2)
            net = 50
            expect("send", call=("send", "b", 50, "confirmed"), Key="b")
    except Mismatch:
        pass
    return rows


def run_arm(root, arm, env, gofmt):
    folder = root / arm
    src = folder / "src"
    original = build.export(arm, src)
    runs = {}
    stages = [
        ("base", []),
        ("cap", [("import limit", LEDGER[arm], "10_000_000_000", "9_000_000_000")]),
        ("holds", list(feature(arm))),
        ("later", list(successor(arm))),
    ]
    executables = {}
    for level, (stage, edits) in enumerate(stages):
        snapshots = {src / p: (src / p).read_bytes() for _, p, *_ in edits}
        for omission in [*sorted({role for role, *_ in edits}), None]:
            for path, data in snapshots.items():
                path.write_bytes(data)
            label = stage if not omission else stage + "_without_" + omission.replace(" ", "_")
            diff = patch(src, challenge(edits, omission), gofmt, env)
            exe = folder / (label + ".exe")
            start = time.perf_counter()
            subprocess.run(["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
                            "-o", exe, "."], check=True, cwd=src, env=env, timeout=300)
            elapsed = time.perf_counter() - start
            executables[label] = exe
            rows = exercise(folder / label, executables["base"], exe, level, executables.get("holds") if level == 3 else None)
            mismatch = "expected" in rows[-1]
            build.check(mismatch == bool(omission), (arm, label, rows[-1]))
            build.check(rows[:8] == [dict(row, binary=exe.name) for row in runs.get("base", dict(rows=rows))["rows"][:8]],
                        "negative control")
            runs[label] = dict(parent=stages[level-1][0] if level else None, omission=omission,
                               patch=diff, binary=build.digest(exe), build_seconds=elapsed,
                               passed=not mismatch, rows=rows)
    print(arm, len(runs), "builds checked", flush=True)
    return dict(original=original, runs=runs)


def main():
    start = time.perf_counter()
    OUT.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=OUT, prefix="changes-") as temp:
        root = Path(temp)
        env = dict(os.environ, GOPROXY="off", GOWORK="off", GOTOOLCHAIN="go1.25.0", GOOS="windows",
                   CGO_ENABLED="0", GOMAXPROCS="3", GOCACHE=str(root / "cache"), GOTMPDIR=temp)
        version, goroot = subprocess.check_output(["go", "env", "GOVERSION", "GOROOT"], env=env, text=True).splitlines()
        build.check(version == "go1.25.0", "compiler")
        gofmt = Path(goroot) / "bin" / "gofmt.exe"
        with ThreadPoolExecutor(2) as pool:
            results = list(pool.map(lambda arm: run_arm(root, arm, env, gofmt), build.ARMS))
        for label in ("base", "cap", "holds", "later"):
            rows = [result["runs"][label]["rows"] for result in results]
            build.check(all(row == rows[0] for row in rows), label)
    report = dict(
        compiler=version, seconds=time.perf_counter()-start, script=build.digest(Path(__file__)),
        scope="Scripted changes, Windows, JSON bank. Elapsed includes shared cache and builds. No human effort inference.",
        controls="First eight commands identical across all binaries. Full variants matched across arms. Omission stops on first mismatch.",
        chain=["base", "cap imports at 9e9 inclusive", "hold and release unposted credits, held transfers blocked",
               "upgrade earlier held snapshot and veto close while any held credit remains"],
        arms=dict(zip(build.ARMS, results)),
    )
    (OUT / "changes.json").write_text(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()

