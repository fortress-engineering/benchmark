"""Matched behavioral fault controls. Only trusted build overlays in a temporary directory."""

import json
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from tempfile import TemporaryDirectory

from campaigns.archive import canonical, fingerprint, identity
from edition2.checkpoints import require
from edition3.exports import ARMS, SCALES, goenv
from edition3.qualification import inventory
from edition31.oracle import trace
from edition31.population import (
    clearing,
    day,
    payment,
    retail,
    service_stock,
    staff,
    warranty,
    work,
)

# Each hunk names the original semantic site. No fault lookup depends on outcomes.
FAULTS = [
    (
        "inclusive warranty deadline",
        [
            ("shop/warranty", "t.Until < s.Day", "t.Until <= s.Day"),
            ("core/warranty", "d.Day > entry.Until", "d.Day >= entry.Until"),
            ("entity/exchange", "today > w.Until", "today >= w.Until"),
            ("warranty/register", "today > a.Until", "today >= a.Until"),
        ],
    ),
    (
        "rounding residual",
        [
            (f, "+ 5000) / 10000", "+ 0) / 10000")
            for f in (
                "shop/journal",
                "core/credit",
                "entity/credit",
                "receivables/credit",
            )
        ],
    ),
    (
        "expiry during reservation",
        [
            ("shop/warehouse", "b.Expires > s.Day", "b.Expires >= s.Day"),
            ("core/stockroom", "day < b.Expires", "day <= b.Expires"),
            ("entity/inventory", "today < bin.Expires", "today <= bin.Expires"),
            ("spares/network", "today < b.Expires", "today <= b.Expires"),
        ],
    ),
    (
        "retry budget",
        [
            (f, "m.Attempts%3", "m.Attempts%4")
            for f in ("shop/export", "core/export", "entity/export", "treasury/queue")
        ],
    ),
]


def challenges(level):
    r = retail(0)
    yield r + [warranty()[0], day(7), warranty()[1]]
    if level:
        yield r + payment()
    if level > 1:
        yield (
            r
            + service_stock()
            + warranty()
            + [
                work("pick", "p", Ref="W", From="N"),
                work("replace", "W", Units=5),
                day(10),
                work("dispatch", "p"),
            ]
        )
    if level > 2:
        seq = r + service_stock() + staff() + payment() + clearing()
        for n in (1, 2, 3):
            if n != 1:
                seq.append(day(n * (n - 1) // 2))
            seq.extend(
                [
                    work("lease", "out", Actor="broker"),
                    work("nack", "out", Actor="broker", Version=n),
                ]
            )
        yield seq


def observe(app, seq):
    run = subprocess.run(
        [app],
        input=b"".join(canonical(c) + b"\n" for c in seq),
        capture_output=True,
        timeout=30,
    )
    require(not run.returncode and not run.stderr, "unrunnable")
    result = list(map(json.loads, run.stdout.splitlines()))
    require(len(seq) == len(result), "partial")
    return result


def faults(out, scale, arm):
    level = SCALES.index(scale)
    base = out / scale / arm
    src = base / "source"
    before = inventory(src)
    require(
        fingerprint(before)
        == json.loads((base / "result.json").read_bytes())["source"],
        "unbound",
    )
    logs = []
    for (label, sites), seq in zip(FAULTS[: level + 1], challenges(level), strict=True):
        path, old, new = sites[ARMS.index(arm)]
        name = "internal/" + path + ".go"
        raw = (src / name).read_bytes()
        require(raw.count(old.encode()) == 1, "mutation site " + name)
        changed = raw.replace(old.encode(), new.encode())
        expected = trace(level, {}, seq)
        good = observe(base / "app.exe", seq)
        require(good == expected, "clean")
        with TemporaryDirectory(dir=base) as temp:
            folder = Path(temp)
            replacement = folder / "mutated.go"
            replacement.write_bytes(changed)
            plan = folder / "overlay.json"
            plan.write_bytes(
                canonical(dict(Replace={str(src / name): str(replacement)}))
            )
            binary = folder / "fault.exe"
            subprocess.run(
                ["go", "build", "-overlay", str(plan), "-o", str(binary), "."],
                cwd=src,
                env=goenv(),
                check=True,
                timeout=240,
            )
            bad = observe(binary, seq)
            differences = [
                i for i, (x, y) in enumerate(zip(good, bad, strict=True)) if x != y
            ]
            require(differences, "undetected " + name)
            i = differences[0]
            logs.append(
                dict(
                    fault=label,
                    site=name,
                    original=identity(raw),
                    mutated=identity(changed),
                    binary=identity(binary.read_bytes()),
                    commands=seq,
                    clean=fingerprint(good),
                    adverse=fingerprint(bad),
                    differences=differences,
                    first=dict(index=i, expected=good[i], observed=bad[i]),
                )
            )
    require(before == inventory(src), "overlay contamination")
    (base / "mutations.json").write_bytes(canonical(logs))
    print("mutations", scale, arm, len(logs), flush=True)


def run(out):
    with ThreadPoolExecutor(2) as pool:
        list(
            pool.map(
                lambda pair: faults(out, *pair), [(s, a) for s in SCALES for a in ARMS]
            )
        )


if __name__ == "__main__":
    run(Path(sys.argv[1]).resolve())
