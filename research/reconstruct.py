"""Reconstruct transient Windows binaries and format-1 envelopes offline.

Run python -B -m research.reconstruct ROOT after restoring both projections.
Only the restored final executable runs. Mutant executables and the private
Go cache are disposable. Repeats require byte-identical retained evidence.
"""

import base64
from concurrent.futures import ThreadPoolExecutor
import difflib
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory

from campaigns.archive import canonical, fingerprint, identity
from commerce.build import ARMS, check, digest, environment, inventory
from commerce.mutations import core, sites
from commerce.recovery import process
from federation.histories import steps
from federation.mutations import controls
from federation.recovery import migrations


def read(path):
    return json.loads(path.read_bytes())


def retain(path, raw):
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.exists():
        check(path.read_bytes() == raw, ("changed reconstruction", path))
    else:
        with path.open("xb") as stream:
            stream.write(raw)


def projection(root, scale, arm):
    build = root / "restored" / scale / arm
    anchor = root / scale / arm / "build.json"
    original = read(anchor)
    restored = read(build / "build.json")
    files = restored["files"]
    check(files == original["files"], build)
    check(restored["source"] == original["source"] == fingerprint(files), build)
    binary = digest(build / "network.exe")
    check(binary == original["products"]["network.exe"], build)
    check(binary == restored["products"]["network.exe"], build)
    network = {
        k.removeprefix("network/"): v
        for k, v in files.items()
        if k.startswith("network/")
    }
    check(inventory(build / "source/network") == network, build)
    return (
        build,
        network,
        dict(
            original_manifest=digest(anchor),
            restored_manifest=digest(build / "build.json"),
            source=restored["source"],
            network=fingerprint(network),
            binary=binary,
        ),
    )


def rebuild(source, env, item, seed):
    family, name, path, pattern, replacement, group = seed
    target = source / path
    raw = target.read_bytes()
    before = raw.decode()
    edited = before
    if pattern is not None:
        edited, n = re.subn(pattern, replacement, before)
        check(n == 1 and edited != before, (name, path))
    diff = "".join(
        difflib.unified_diff(
            before.splitlines(True), edited.splitlines(True), fromfile=path, tofile=path
        )
    )
    verdict = "accepted" if family == "valid" else "rejected"
    expected = dict(family=family, path=path, group=group, diff=diff, verdict=verdict)
    check(all(item[k] == v for k, v in expected.items()), (name, "report drift"))
    out = source.parent / (name + ".exe")
    try:
        target.write_bytes(edited.encode())
        subprocess.run(
            ["go", "build", "-trimpath", "-o", out, "."],
            cwd=source,
            env=env,
            check=True,
            timeout=240,
        )
        actual = digest(out)
        check(actual == item["binary"], (name, actual, item["binary"]))
    finally:
        out.unlink(missing_ok=True)
        target.write_bytes(raw)
        check(target.read_bytes() == raw, (name, "rollback"))
    return dict(
        path=path,
        input=identity(raw),
        edited=identity(edited.encode()),
        substitution=fingerprint(seed),
        diff=identity(diff.encode()),
        recorded=item["binary"],
        rebuilt=actual,
        verdict=verdict,
        matched=True,
    )


def recover(root, output, arm, binary, pin, temp):
    folder = root / "restart-serialized" / arm
    record = read(folder / "record.json")
    check(record["binary"] == pin, arm)
    results = {}
    for backend in ("journal", "register"):
        for name, before, *_ in migrations():
            for point in ("prepared", "after"):
                case = name + "-" + point
                key = backend + "/" + case
                raw = (folder / (key + ".jsonl")).read_bytes()
                check(identity(raw) == record["events"][key + ".jsonl"], key)
                first = json.loads(raw.splitlines()[0])
                commands = first["commands"]
                expected = [dict(c, Format=1) for c in steps(before)]
                check(canonical(commands) == canonical(expected), key)
                home = temp / key
                home.mkdir(parents=True)
                reply = process(binary, home, backend, commands)
                check(first["exit"] == reply["exit"] == 0, key)
                check(first["stderr"] == reply["stderr"] == "", key)
                check(first["stdout"] == reply["stdout"], key)

                envelope = (home / (name + ".json")).read_bytes()
                stored = json.loads(envelope)
                payload = base64.b64decode(stored["Payload"], validate=True)
                # Legacy storage elides Revision and checksums only payload bytes.
                legacy = dict(
                    Format=1, Payload=stored["Payload"], Digest=identity(payload)
                )
                check(canonical(stored) == canonical(legacy), key)
                pair = folder / (key + ".json")
                recorded = read(pair)["before"]
                check(identity(payload) == recorded, key)
                dest = output / "envelopes" / arm / (key + ".json")
                retain(dest, envelope)
                results[key] = dict(
                    history=identity(raw),
                    commands=fingerprint(commands),
                    stdout=identity(reply["stdout"].encode()),
                    pair=digest(pair),
                    recorded=recorded,
                    recovered=identity(payload),
                    envelope=identity(envelope),
                    path=dest.relative_to(output).as_posix(),
                    matched=True,
                )
    return dict(record=digest(folder / "record.json"), cases=results)


def reconstruct(root):
    check(sys.platform == "win32", "Windows restoration required")
    root = Path(root).resolve(strict=True)
    output = root / "reconstructed"
    output.mkdir(exist_ok=True)
    report = dict(
        schema="reconstruction/1", projections={}, mutations={}, migrations={}
    )
    with TemporaryDirectory(dir=output) as scratch:
        work = Path(scratch)
        env = dict(environment(work / "go-cache"), GOOS="windows", GOARCH="amd64")
        version = (
            subprocess.check_output(
                ["go", "env", "GOVERSION"], env=env, cwd=work, timeout=30
            )
            .decode()
            .strip()
        )
        check(version == "go1.25.0", version)
        report["toolchain"] = version

        def restore(arm):
            build, network, pins = projection(root, scale, arm)
            temp = work / scale / arm
            source = temp / "network"
            shutil.copytree(build / "source/network", source)
            check(inventory(source) == network, arm)
            products = {}
            for suite, seeds in suites:
                path = root / suite / arm / "report.json"
                items = read(path)
                plan = list(seeds(arm))
                check(set(items) == {s[1] for s in plan}, path)
                products[suite] = dict(
                    report=digest(path),
                    cases={s[1]: rebuild(source, env, items[s[1]], s) for s in plan},
                )
                print(arm, suite, len(plan), "matched", flush=True)
            check(inventory(source) == network, arm)
            recovery = None
            if scale == "final":
                recovery = recover(
                    root, output, arm, build / "network.exe", pins["binary"], temp
                )
                print(arm, "migrations", len(recovery["cases"]), "matched", flush=True)
            return pins, products, recovery

        with ThreadPoolExecutor(2) as pool:
            for scale, suites in (
                ("large", [("mut_final", sites), ("core1", core)]),
                ("final", [("controls", controls)]),
            ):
                for arm, (pins, products, recovery) in zip(
                    ARMS, pool.map(restore, ARMS), strict=True
                ):
                    report["projections"][scale + "/" + arm] = pins
                    for suite, data in products.items():
                        report["mutations"][suite + "/" + arm] = data
                    if recovery:
                        report["migrations"][arm] = recovery
    retain(output / "report.json", canonical(report))
    return report


if __name__ == "__main__":
    print(fingerprint(reconstruct(sys.argv[1])))
