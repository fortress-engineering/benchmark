"""Independent precedence probes, separate from the scale denominator."""

from pathlib import Path
import sys

from .incidents import START, works, steps
from .qualification import ARMS, application, digest, read, run, write, compare, Review
from .scale import outputs


def witness():
    seq = steps(START + works(1))
    expected = outputs(seq)
    probes = [
        (
            "commission F2 Ref=Z Actor=head Kind=data Amount=0 Fault=offline",
            "invalid",
            None,
        ),
        (
            "commission F2 Ref=Z Actor=head Kind=other Amount=1 Fault=lost",
            "invalid",
            None,
        ),
        (
            "commission F2 Ref=A1 Actor=head Kind=data Amount=0 Fault=lost",
            "duplicate",
            None,
        ),
        (
            "commission F1 Ref=Z Actor=head Kind=data Amount=0 Fault=offline",
            "duplicate",
            None,
        ),
        (
            "commission F2 Ref=A1 Actor=head Kind=data Amount=5 Fault=lost",
            "duplicate",
            None,
        ),
        (
            "commission F2 Ref=Z Actor=head Kind=data Amount=5 Fault=offline",
            "deferred",
            None,
        ),
        ("commission F2 Ref=Z Actor=head Kind=data Amount=5", "missing", None),
        ("facility F2", "missing", None),
        ("facility F1", "ok", {"F1": "A1:X:head:50:power:operating:0"}),
        ("ledger", "ok", {"loss": "1:1:0:0"}),
    ]
    for suffix, code, rows in probes:
        seq.extend(steps("outage " + suffix))
        expected.append(dict(Code=code, Rows=rows))
    audit = Review()
    compare("secondary", seq, expected, [audit.execute(c) for c in seq])
    compare("primary", seq, expected, outputs(seq))
    return seq, expected


def qualify(build, dest, replay=False):
    seq, expected = witness()
    if not replay:
        dest.mkdir(parents=True)
    for arm in ARMS:
        binary, _ = application(build, arm)
        for peer in ("register", "journal"):
            filename = dest / (arm + "-" + peer + ".json")
            if not replay:
                data = run(binary, seq, dest / arm / peer, peer)
                write(filename, dict(binary=digest(binary), commands=seq, rows=data))
            report = read(filename)
            compare((arm, peer), seq, expected, report["rows"])
            if report != dict(binary=digest(binary), commands=seq, rows=expected):
                raise ValueError("guard identity")


if __name__ == "__main__":
    qualify(
        *(Path(p).absolute() for p in sys.argv[1:3]), replay=sys.argv[3:] == ["replay"]
    )
