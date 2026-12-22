"""Warm-cache disposable development checks. Never a substitute for cold builds."""

import json
import sys
import subprocess
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
from .qualification import compare, run
from .model import Model
from .cases import histories
from .build import ARMS, project, environment, check, digest


def one(arm, root, groups):
    dst = root / arm
    project(arm, dst / "source")
    env = environment(root.parent / "early/go-cache")
    source = dst / "source/network"
    binary = dst / "network.exe"
    subprocess.run(
        ["go", "build", "-trimpath", "-o", str(binary), "."],
        cwd=source,
        env=env,
        check=True,
    )
    results = {}
    for name, seq in histories():
        if groups and name not in groups:
            continue
        model = Model()
        wants = [model.execute(c) for c in seq]
        actual = run(binary, seq, dst / name)
        results[name] = actual
        compare((name, arm), seq, wants, actual)
    check(results and (not groups or set(results) == set(groups)), "empty")
    (dst / "observations.json").write_text(
        json.dumps(dict(binary=digest(binary), rows=results))
    )
    print(arm, sum(map(len, results.values())), flush=True)


if __name__ == "__main__":
    root = Path(sys.argv[1]).absolute()
    root.mkdir(parents=True)
    arms = sys.argv[2].split(",") if sys.argv[2] != "all" else ARMS
    with ThreadPoolExecutor(3) as pool:
        list(pool.map(lambda arm: one(arm, root, sys.argv[3:]), arms))
