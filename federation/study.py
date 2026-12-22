"""Trace actual file visits and verify matched provider contrasts."""

from pathlib import Path
import sys
import json
from commerce import sensitivity
from commerce.build import ARMS, check
from commerce.study import census
from .build import ROOT
from .oracle import Group
from .scale import portfolio, owners
from .qualification import write


def extra(data, exe, target):
    for name, seq in portfolio():
        key = "group-" + name
        check(key not in data, key)
        data[key] = sensitivity.trace(exe, seq, target / key, Group)


def study(src, out):
    sensitivity.run(src, out, extra=extra)
    host = {"network/" + p.name for p in (ROOT / "host").glob("*.go")}
    arms = {}
    for arm in ARMS:
        record = census(src / arm, out / arm, extension=owners(), common=host)
        routes = json.loads((out / arm / "routes.json").read_bytes())
        interactions = {}
        owned = owners()
        for name, rows in routes.items():
            if not name.startswith("group-"):
                continue
            for j, sample in enumerate(rows):
                c = sample["command"]
                op = c["Service"] + "." + c["Op"]
                targets = sensitivity.contacts(sample)
                check(len(targets) <= 1, (name, j))
                if op in owned and targets:
                    interactions.setdefault(op + targets[0], [name, j])
        check(
            all(
                any(key.endswith(">" + provider) for key in interactions)
                for provider in (
                    "charter.sign",
                    "switchboard.commit",
                    "bureau.receive",
                    "warehouse.dispatch",
                    "treasury.wire",
                    "project.certificate",
                    "outage.finding",
                    "metering.consumption",
                )
            ),
            arm,
        )
        record["contacts"] = interactions
        print(
            arm,
            record["inventory"]["production"],
            len(interactions),
            record["unentered"],
            flush=True,
        )
        arms[arm] = record
    check(len({frozenset(v["contacts"]) for v in arms.values()}) == 1, "peer drift")
    write(
        out / "study.json",
        dict(identity="group/1", arms=arms, responsibilities=owners()),
    )


if __name__ == "__main__":
    study(*(Path(v).absolute() for v in sys.argv[1:]))
