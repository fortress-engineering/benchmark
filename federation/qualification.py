"""Offline peer-equivalence and scope evidence. No connection to trial dispatch."""

from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import json
import sys
from campaigns.archive import canonical, fingerprint
from commerce.build import ARMS, digest, check, inventory
from commerce.qualification import compare, run
from .review import Review
from commerce.scale import portfolio as network
from commerce import linux
from .scale import experiments, outputs, verify


def truth():
    cases = {}
    for name, seq in experiments():
        check(name not in cases and 0 < len(seq) <= 10000, name)
        audit = Review()
        wants = outputs(seq)
        compare(name, seq, wants, [audit.execute(c) for c in seq])
        cases[name] = [seq, wants]
    for name, seq in network():
        key = "network-" + name
        check(key not in cases, key)
        audit = Review()
        wants = outputs(seq)
        compare(key, seq, wants, [audit.execute(c) for c in seq])
        cases[key] = [seq, wants]
    return cases


def scope_for(cases):
    return verify({k: v for k, v in cases.items() if not k.startswith("network-")})


def write(path, data):
    with path.open("xb") as f:
        f.write(canonical(data))


def read(path):
    return json.loads(path.read_bytes())


def application(build, arm):
    report = read(build / arm / "build.json")
    check(report["files"] == inventory(build / arm / "source"), "inventory")
    check(report["source"] == fingerprint(report["files"]), "source identity")
    binary = build / arm / "network.exe"
    check(digest(binary) == report["products"][binary.name], "binary identity")
    return binary, report


def attest(build, dest):
    expected = truth()
    check(read(dest / "truth.json") == expected, "truth")
    scope = scope_for(expected)
    check(not scope["missing"] and read(dest / "scope.json") == scope, "coverage")
    result = {}
    for arm in ARMS:
        binary, record = application(build, arm)
        outcomes = {}
        for peer in ("register", "journal"):
            path = dest / (arm + "-" + peer + ".json")
            report = read(path)
            check(
                report["binary"] == digest(binary)
                and report["arm"] == arm
                and report["peer"] == peer,
                "subject",
            )
            check(
                report["rows"] == {k: v for k, (_, v) in expected.items()}, "transcript"
            )
            outcomes[peer] = digest(path)
        result[arm] = dict(
            source=record["source"], binary=digest(binary), reports=outcomes
        )
    return dict(
        schema="group-qualification/1",
        arms=result,
        scope=fingerprint(scope),
        commands=sum(len(seq) for seq, _ in expected.values()),
    )


def qualify(build, dest):
    dest.mkdir(parents=True)
    expected = truth()
    write(dest / "truth.json", expected)
    scope = scope_for(expected)
    write(dest / "scope.json", scope)
    check(not scope["missing"], scope["missing"])

    observe(build, dest, ARMS)
    write(dest / "replay.json", attest(build, dest))


def observe(build, dest, arms):
    expected = read(dest / "truth.json")
    check(
        arms and set(arms) <= set(ARMS) and len(set(arms)) == len(arms), "invalid arms"
    )

    def one(arm):
        binary, _ = application(build, arm)
        for peer in ("register", "journal"):
            rows = {}
            for name, (seq, want) in expected.items():
                got = run(binary, seq, dest / arm / peer / name, peer)
                rows[name] = got
                if got != want:
                    write(dest / arm / peer / (name + ".failed.json"), got)
                    compare((arm, peer, name), seq, want, got)
            write(
                dest / (arm + "-" + peer + ".json"),
                dict(arm=arm, binary=digest(binary), peer=peer, rows=rows),
            )
            print(arm, peer, len(rows), flush=True)

    with ThreadPoolExecutor(4) as pool:
        list(pool.map(one, arms))


if __name__ == "__main__":
    build, dest = (Path(p).absolute() for p in sys.argv[1:3])
    if sys.argv[3:] == ["replay"]:
        check(read(dest / "replay.json") == attest(build, dest), "replay drift")
    elif sys.argv[3:4] == ["observe"]:
        observe(build, dest, sys.argv[4:] or ARMS)
    elif sys.argv[3:] == ["attest"]:
        write(dest / "replay.json", attest(build, dest))
    elif sys.argv[3:] == ["linux"]:
        linux.linux(build, dest / "linux", read(dest / "truth.json"))
    elif len(sys.argv) == 3:
        qualify(build, dest)
    else:
        raise ValueError("BUILD DEST [observe [arms...] | linux | attest | replay]")
