"""Seeded conservation across independently committed authorities."""

from concurrent.futures import ThreadPoolExecutor
from random import Random
from pathlib import Path
import sys
import json
from .build import ARMS, check, digest
from .cases import m, w, stock
from .collisions import history
from .qualification import compare, run


def population(seed):
    rng = Random(seed)
    seq = [w("site", "A", Units=1024)]
    amounts = taxes = accepted = scrap = 0
    for i in range(6):
        key = f"o{i}"
        units = rng.randint(5, 85)
        price = rng.randint(units * 2, 99999)
        tax = rng.choice([price, 0, rng.randint(1, price - 1)])
        amounts += price
        taxes += tax
        seq.extend(
            [
                m("order", key, SKU="s", Units=units, Amount=price, Tax=tax),
                m("fund", key, Amount=price),
            ]
        )
        rem = units
        while rem:
            n = rng.randint(1, rem)
            rem -= n
            k = key + "a" + str(rem)
            disposition = rng.choice(["release", "scrap"])
            if disposition == "release":
                accepted += n
            else:
                scrap += n
            seq.extend(
                [
                    m("request", k, Ref=key, Units=n, Actor="buyer", Site="A"),
                    m("collect", k, Fault="lost"),
                    w("inspect", k, Actor="dock", Kind=disposition),
                    m("collect", k),
                    m("confirm", k, Actor="manager"),
                    m("refund", k, Ref=k, Actor="finance"),
                    m("authorize", k, Actor="owner"),
                    m("send", k, Fault="lost"),
                    m("statement", k, Ref=k, Amount=1, Actor="upload"),
                    m("reconcile", k),
                    m("payment", k),
                ]
            )
            hi, lo = units - rem, units - rem - n
            amount = sum(hi * v // units - lo * v // units for v in (price - tax, tax))
            if amount == 1:
                seq.append(m("match", k, Actor="auditor"))
            else:
                seq.append(m("correct", k, Amount=amount, Actor="auditor"))
    seq.extend(
        [
            m("balance"),
            stock(),
            m("close", Day=1),
            m("book", Day=1),
            dict(Service="bank", Op="audit"),
        ]
    )
    expected = history(seq)
    for c, r in zip(seq, expected, strict=True):
        check(r["Code"] == ("deferred" if "Fault" in c else "ok"), (c, r))
    check(expected[-5]["Rows"] == {"cash": f"0:0:0:{amounts}:{taxes}:1"}, "money")
    check(
        expected[-4]["Rows"] == {"s": f"{accepted}:0:0:{scrap}:{1024 - accepted}:open"},
        "physical stock",
    )
    check(expected[-2]["Rows"] == {"1": f"{amounts}:{taxes}:0:0:0"}, "closed period")
    receipts = expected[-1]["Rows"]
    check(
        len(receipts) == sum(c["Op"] == "request" for c in seq)
        and sum(int(s.split(":")[1]) for s in receipts.values()) == amounts,
        "bank",
    )
    return seq, expected


def prove(build, out):
    out.mkdir(parents=True)
    truth = {str(i): population(i) for i in range(12)}
    (out / "laws.json").write_text(json.dumps(truth))

    def one(arm):
        exe = build / arm / "network.exe"
        observations = {}
        for key, (commands, wants) in truth.items():
            actual = run(
                exe,
                commands,
                out / arm / key,
                provider="journal" if int(key) % 2 else "register",
            )
            observations[key] = actual
            compare((key, arm), commands, wants, actual)
        (out / (arm + ".json")).write_text(
            json.dumps(dict(binary=digest(exe), rows=observations))
        )
        print(arm, sum(map(len, observations.values())), flush=True)

    with ThreadPoolExecutor(4) as pool:
        list(pool.map(one, ARMS))


if __name__ == "__main__":
    prove(*(Path(x).absolute() for x in sys.argv[1:3]))
