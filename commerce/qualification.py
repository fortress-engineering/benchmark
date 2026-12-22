"""Compare full service transcripts in isolated directories."""

from pathlib import Path
import json
import sys
import os
import subprocess
from concurrent.futures import ThreadPoolExecutor

from .build import ARMS, check, digest
from .scale import portfolio as histories
from .model import Model


def run(bin, seq, home, provider="register", *, resume=False):
    if resume:
        check(home.is_dir(), "resume requires prior state")
    else:
        home.mkdir(parents=True)
    env = {k: os.environ[k] for k in ("SystemRoot", "WINDIR") if k in os.environ}
    env["NETWORK_BANK"] = provider
    env["GROUP_CLEARING"] = provider
    p = subprocess.run(
        [bin],
        cwd=home,
        input="".join(json.dumps(c) + "\n" for c in seq).encode(),
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        env=env,
        timeout=120,
    )
    check(p.returncode == 0 and not p.stderr, (p.returncode, p.stderr[:512]))
    return [json.loads(x) for x in p.stdout.splitlines()]


def compare(name, seq, expected, actual):
    check(len(actual) == len(seq) == len(expected), name)
    for i, (want, got) in enumerate(zip(expected, actual, strict=True)):
        check(got == want, (name, i, seq[i], want, got))


def matrix(build, output, arms=ARMS, second=True):
    if second:
        from .audit import Audit
    output.mkdir(parents=True)
    cases = {}
    for name, seq in histories():
        spec = Model()
        wants = [spec.execute(c) for c in seq]
        if second:
            other = Audit()
            compare(name, seq, wants, [other.execute(c) for c in seq])
        cases[name] = (seq, wants)
    (output / "truth.json").write_text(json.dumps(cases))

    def one(arm):
        binary = build / arm / "network.exe"
        data = {}
        for name, (seq, wants) in cases.items():
            got = run(binary, seq, output / arm / name)
            data[name] = got
        (output / (arm + ".json")).write_text(
            json.dumps(dict(binary=digest(binary), rows=data))
        )
        for name, (seq, wants) in cases.items():
            compare((arm, name), seq, wants, data[name])
        print(arm, sum(map(len, data.values())), flush=True)

    with ThreadPoolExecutor(4) as pool:
        list(pool.map(one, arms))


if __name__ == "__main__":
    matrix(*(Path(x).absolute() for x in sys.argv[1:3]), sys.argv[3:] or ARMS)
