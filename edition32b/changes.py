"""Positive maintenance controls. Edits are measurement fixtures, never
participant instructions. Each revision is compiled from pristine source."""

from pathlib import Path
import json
import shutil
import sys
import subprocess
import re
import time
import difflib
from concurrent.futures import ThreadPoolExecutor
from .build import ARMS, check, environment, inventory, digest
from .freight import h, freight
from .collisions import history
from .qualification import run, compare
from .mutations import sites


def change_set(arm):
    rules = {name: path for family, name, path, *rest in sites(arm)}
    claim = "fleet/claims.go fleet/claims.go internal/domain/freight_claims.go freight/recovery.go".split()[
        ARMS.index(arm)
    ]
    return dict(
        climate=(rules["thermal"], r"> 80\b", "> 75"),
        penalty=(rules["delay"], r"min\(20, (days|late)\)", r"min(20, 2 * \1)"),
        deadline=(claim, r"Discharge\+30", "Discharge+45"),
    )


def exercise(build, out, arm):
    dest = out / arm
    source = dest / "network"
    shutil.copytree(build / arm / "source/network", source)
    original = inventory(source)
    results = {}

    def compile_variant(name, include):
        begin = time.monotonic()
        exe = dest / (name + ".exe")
        patches = {}
        backup = {}
        for rule, (path, pattern, sub) in change_set(arm).items():
            if rule not in include:
                continue
            p = source / path
            backup[p] = p.read_bytes()
            data = backup[p].decode()
            new, n = re.subn(pattern, sub, data)
            check(n == 1, (rule, n))
            p.write_bytes(new.encode())
            patches[rule] = "".join(
                difflib.unified_diff(
                    data.splitlines(True),
                    new.splitlines(True),
                    fromfile=path,
                    tofile=path,
                )
            )
        subprocess.run(
            ["go", "build", "-trimpath", "-o", exe, "."],
            cwd=source,
            env=environment(build / "go-cache"),
            check=True,
            timeout=200,
        )
        for p, prior in backup.items():
            p.write_bytes(prior)
        check(original == inventory(source), "source restore")
        results[name] = dict(
            patches=patches, seconds=time.monotonic() - begin, product=digest(exe)
        )
        return exe

    seq = freight()
    seq[53] = dict(seq[53], Amount=75)
    base = history(seq)
    check(base[54]["Rows"]["j"] == "3:3:0:20:80", "nonexcursion")

    def revised(with_penalty):
        # Derived by hand. Index 49 is 8C, now an excursion.
        rows = history(freight())
        rows[54] = dict(Code="ok", Rows={"j": "3:3:1:20:80"})
        if with_penalty:
            for i, key, value in [
                (72, "d", "734:0:1:20:20"),
                (76, "j", "1801:120:80:75:1846"),
                (77, "first", "B:4:1:1801:120:80:0:1921"),
                (78, "first", "B:4:1:1801:120"),
            ]:
                rows[i] = dict(Code="ok", Rows={key: value})
        return rows

    # Distinguish omitted work from multiple accepted paths.
    local = compile_variant("local", {"climate"})
    coordinated = compile_variant("combined", {"climate", "penalty"})
    incomplete = compile_variant("incomplete", {"penalty"})
    final = compile_variant("handoff", set(change_set(arm)))
    full = revised(True)
    for label, app, expected, first in [
        ("original", build / arm / "network.exe", base, 54),
        ("local", local, revised(False), 72),
        ("incomplete", incomplete, None, 54),
        ("combined", coordinated, full, None),
        ("handoff", final, full, None),
    ]:
        got = run(app, seq, dest / label)
        index = next(
            (i for i, (x, y) in enumerate(zip(got, full, strict=True)) if x != y), None
        )
        check(index == first, (label, index, first))
        if expected:
            compare(label, seq, expected, got)
        results.setdefault(label, {}).update(observed=got, first=index)
    # Restart on the prior revision's durable state, allow the previously
    # late claim, honor both sides of the boundary and retain the old seal.
    for day, app, code in [
        (49, final, "ok"),
        (50, final, "late"),
        (49, coordinated, "late"),
    ]:
        label = app.stem + str(day)
        root = dest / label
        shutil.copytree(dest / "combined", root)
        commands = [
            h("advance", Day=day),
            h("claim", "late", Ref="d", Actor="admin", Amount=0),
            h("statement", "first"),
            h("economics"),
        ]
        want = [
            dict(Code="ok", Rows=None),
            dict(Code=code, Rows=None),
            full[77],
            dict(
                Code="ok",
                Rows={
                    "j": "1801:120:" + ("100" if code == "ok" else "80") + ":75:1846"
                },
            ),
        ]
        got = run(app, commands, root, resume=True)
        compare(label, commands, want, got)
        results[label] = dict(steps=commands, observed=got)
    (dest / "report.json").write_text(json.dumps(results))
    print(arm, "maintenance passed", flush=True)


if __name__ == "__main__":
    build, out = (Path(x).absolute() for x in sys.argv[1:3])
    out.mkdir(parents=True)
    with ThreadPoolExecutor(3) as pool:
        list(pool.map(lambda a: exercise(build, out, a), ARMS))
