"""Targeted rule controls on disposable copies, independent of trial tasks."""

from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import re
import sys
from commerce.build import ARMS, check
from commerce.mutations import one
from .scale import outputs, portfolio
from .build import ROOT


def controls(arm):
    root = ROOT / arm
    toll = r"return (number\(transfer\[1\]\)|payment\.Principal|f\.Principal|principal) \+ (number\(transfer\[2\]\)|payment\.Toll|f\.Toll|toll),"
    for family, name, scope, pattern, replacement, case in [
        ("valid", "commutative", "projects", toll, r"return \2 + \1,", "improvements"),
        ("cost", "surcharge", "projects", toll, r"return \1 - \2,", "improvements"),
        (
            "calendar",
            "inclusive",
            "projects",
            r"if (day|c\.Day) > 365000 \{",
            r"if \1 >= 365000 {",
            "constraints",
        ),
        ("control", "wrong-refusal", "finance", '"quota"', '"budget"', "quota"),
        (
            "lineage",
            "effectivity",
            "records",
            '== "accepted"',
            '== "rejected"',
            "retention",
        ),
        (
            "liability",
            "rounding",
            "continuity",
            r"\+ 5_?000\) / 10_?000",
            "+ 15000) / 10000",
            "breakdown",
        ),
    ]:
        files = [
            p
            for p in (root / scope).rglob("*.go")
            if not p.name.endswith("_test.go")
            and re.search(pattern, p.read_text(encoding="utf8"))
        ]
        check(len(files) == 1, (name, arm, files))
        yield (
            family,
            name,
            "group/" + files[0].relative_to(root).as_posix(),
            pattern,
            replacement,
            case,
        )


if __name__ == "__main__":
    build, out = map(lambda p: Path(p).absolute(), sys.argv[1:3])
    out.mkdir(parents=True)
    cases = dict(portfolio())
    with ThreadPoolExecutor(3) as pool:
        list(pool.map(lambda a: one(build, out, a, controls, cases, outputs), ARMS))
