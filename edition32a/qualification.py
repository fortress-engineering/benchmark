"""Offline paired differential, persistent-state and process recovery qualification."""

from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from random import Random
from threading import Barrier
import json
import sys
import time

from . import model, receipts
from .build import ARMS, check, digest, inventory
from .peer import Driver


def imported(units=11, total=1000, name="order"):
    return dict(Op="import", Units=units, Total=total, ID=name)


def grant(key="a", units=3, name="order"):
    return dict(Op="grant", Key=key, Units=units, ID=name)


def action(op, key="a", fault=""):
    return dict(Op=op, Key=key, Fault=fault)


CLOSE = dict(Op="close")
REPORT = dict(Op="report")
SEND = action("send")
RECON = action("reconcile")
REV = action("reverse")
BASE = [imported(), grant()]
TRACE = BASE + [
    RECON,
    action("send", fault="offline"),
    action("send", fault="lost"),
    CLOSE,
    RECON,
    SEND,
    CLOSE,
    REV,
    grant(),
    REV,
    CLOSE,
    REPORT,
]


def portfolio():
    yield "retail", TRACE
    yield (
        "boundaries",
        [
            {},
            REPORT,
            grant(),
            REV,
            SEND,
            RECON,
            grant(""),
            imported(name=""),
            imported(0),
            imported(10001),
            imported(1, 0),
            imported(1, 10**10 + 1),
            imported(10000, 10**10),
            imported(),
            grant(units=0),
            grant(units=10001),
            grant(units=10000),
            grant("b"),
            grant("a", 1, "x"),
            SEND,
            CLOSE,
            REV,
            grant("c"),
            CLOSE,
            REPORT,
        ],
    )
    yield "dust", [imported(5, 1), grant(), grant(units=5), SEND, REV, CLOSE]
    yield (
        "retry",
        BASE
        + [
            REV,
            action("send", fault="mismatch"),
            RECON,
            action("send", fault="lost"),
            SEND,
            SEND,
            RECON,
            CLOSE,
            REV,
        ],
    )
    yield (
        "migrate",
        [dict(c, Version=1) for c in TRACE[:7]]
        + [REPORT, dict(REV, Version=1), REPORT, CLOSE, dict(REPORT, Version=1)],
    )
    yield (
        "collision",
        BASE
        + [
            imported(3, 25, "other"),
            grant("a", 2, "other"),
            grant("b", 2, "other"),
            SEND,
            action("send", "b"),
            CLOSE,
        ],
    )
    for seed in range(12):
        rng = Random(32000 + seed)
        n = rng.randint(3, 40)
        total = rng.randint(100, 10**7)
        seq = [imported(n, total)]
        left = n
        while left:
            part = rng.randint(1, left)
            k = str(left)
            c = grant(k, part)
            seq += [
                c,
                c,
                action("send", k, rng.choice(["offline", "lost", "mismatch", ""])),
                action("reconcile", k),
                action("send", k),
            ]
            if rng.randrange(2):
                seq.append(CLOSE)
            left -= part
        seq.append(REPORT)
        yield f"split-{seed}", seq
        for _ in range(20):
            op = rng.choice(
                ["reverse", "grant", "send", "report", "reconcile", "close"]
            )
            seq = seq + [
                dict(
                    Op=op,
                    Key=str(rng.randint(1, n)),
                    ID="order",
                    Units=rng.randint(-1, 3),
                    Version=rng.choice([1, 2, 3]),
                )
            ]
        yield f"churn-{seed}", seq


def truth(seq):
    a = model.evaluate(seq)
    b = receipts.evaluate(seq)
    check(a == b, ("oracle disagreement", seq, a[-1], b[-1]))
    return a


def score(name, seq, got):
    expected = truth(seq)
    check(len(got) == len(seq), "incomplete")
    for i, (x, y) in enumerate(zip(got, expected, strict=True)):
        check(x == y, (name, i, seq[i], x, y))
    if name.startswith("split-"):
        check(got[-1][0]["Net"] == seq[0]["Total"], "split conservation")
    if name == "retail":
        last = got[-1][0]
        check(
            last["Closed"] == {"1": 0, "2": 272, "3": 0}
            and last["Remaining"] == {"order": 8},
            "hand calculation",
        )


def run(exe, out, provider):
    results = {}
    for name, seq in portfolio():
        with Driver(exe, out / name, provider) as client:
            for i, c in enumerate(seq):
                if i == 7 or name == "retail":
                    client.stop()
                client.step(c)
            score(name, seq, [r for c, r in client.log])
            results[name] = client.log
    for cut in ("before", "after"):
        for i, seq in enumerate(
            [BASE, BASE + [SEND], BASE + [SEND, CLOSE], BASE + [SEND, CLOSE, REV]]
        ):
            name = f"cut-{cut}-{i}"
            with Driver(exe, out / name, provider) as client:
                prefix = seq[:-1]
                for c in prefix:
                    client.step(c)
                cmd = seq[-1]
                expected_call = truth(seq)[-1][1]
                check(client.step(dict(cmd, Cut=cut)) == (None, expected_call), name)
                effective = seq if cut == "after" else prefix
                if cut == "before" and cmd == SEND:
                    effective = prefix + [dict(SEND, Fault="lost")]
                suffix = [REPORT, RECON, SEND, CLOSE, REV, REPORT]
                got = [client.step(c) for c in suffix]
                check(got == truth(effective + suffix)[-len(suffix) :], name)
                results[name] = client.log
    with Driver(exe, out / "race", provider) as client:
        client.step(imported())
        barrier = Barrier(2)

        def take(k):
            barrier.wait(timeout=10)
            return client.step(grant(k, 7))

        with ThreadPoolExecutor(2) as pool:
            res = list(pool.map(take, ["red", "blue"]))
        check(sorted(x[0]["Code"] for x in res) == ["ok", "shortage"], "resource race")
        client.stop()
        client.step(REPORT)
        score("race", [c for c, r in client.log], [r for c, r in client.log])
        results["race"] = client.log
    return results


def qualify(base, out):
    check(not out.exists(), "fresh results")
    out.mkdir(parents=True)

    def job(arm):
        folder = base / arm
        build = json.loads((folder / "build.json").read_bytes())
        exe = folder / "app.exe"
        check(
            digest(exe) == build["windows"]
            and inventory(folder / "source") == build["files"],
            "build",
        )
        start = time.perf_counter()
        comparable = []
        for provider in ("json", "db"):
            results = run(exe, out / arm / provider, provider)
            (out / arm / (provider + ".json")).write_text(
                json.dumps(results, sort_keys=True)
            )
            results.pop("race")
            comparable.append(results)
        check(comparable[0] == comparable[1], "provider drift")
        print(
            arm,
            len(results) + 1,
            sum(map(len, results.values())) + 4,
            time.perf_counter() - start,
            flush=True,
        )
        return comparable[0]

    with ThreadPoolExecutor(4) as pool:
        logs = list(pool.map(job, ARMS))
    check(all(log == logs[0] for log in logs), "differential drift")


if __name__ == "__main__":
    qualify(*(Path(x).resolve() for x in sys.argv[1:]))
