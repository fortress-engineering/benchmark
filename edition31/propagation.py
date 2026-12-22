"""Intervene on prior commands, without editing a treatment or its tests."""

import json
import sys
from pathlib import Path

from campaigns.archive import canonical, fingerprint
from edition2.checkpoints import require
from edition3.exports import ARMS, SCALES, resources
from edition3.oracle import directory
from edition31.mutations import observe
from edition31.oracle import trace
from edition31.scale import specification


def interventions(level, tables, rows, spec):
    for label, (n, _, last) in spec["links"].items():
        seq, expected = rows[n]
        producer, consumer = [part.split(":")[1] for part in label.split()]
        require(seq[last]["Op"] == consumer and expected[last]["Code"] == "ok", label)
        # Remove exactly one successful producer. Prefer the nearest witness.
        for j in range(last - 1, -1, -1):
            if seq[j].get("Op") != producer or expected[j]["Code"] != "ok":
                continue
            commands = seq[:j] + seq[j + 1 : last + 1]
            result = trace(level, tables, commands)
            writes = [
                k
                for k in spec["writes"].get(consumer, [])
                if expected[last]["State"].get(k) != expected[last - 1]["State"].get(k)
                and expected[last]["State"].get(k) != result[-1]["State"].get(k)
            ]
            if result[-1]["Code"] != "ok" or writes:
                yield (
                    label,
                    dict(
                        case=n,
                        omit=j,
                        consumer=last,
                        commands=commands,
                        replies=result,
                        expected=expected[last]["Code"],
                        observed=result[-1]["Code"],
                        changed=writes,
                    ),
                )
                break
        else:
            raise ValueError("no propagation " + label)


def run(cache, out):
    for i, s in enumerate(SCALES):
        tables = directory(resources(cache, i))
        rows = [
            json.loads(line)
            for line in (out / (s + ".jsonl")).read_bytes().splitlines()
        ]
        tests = json.loads((out / s / ARMS[0] / "result.json").read_bytes())["tests"]
        spec = specification(i, rows, tests)
        cases = dict(interventions(i, tables, rows, spec))
        for a in ARMS:
            for label, r in cases.items():
                actual = observe(out / s / a / "app.exe", r["commands"])
                require(
                    canonical(actual) == canonical(r["replies"]),
                    s + "/" + a + "/" + label,
                )
                r.setdefault("observations", {})[a] = fingerprint(actual)
        (out / s / "propagation.json").write_bytes(canonical(cases))
        print(s, len(cases), flush=True)


if __name__ == "__main__":
    run(*[Path(arg).resolve() for arg in sys.argv[1:]])
