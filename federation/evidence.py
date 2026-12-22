"""Read-only Enterprise evidence replay. Never invoke the retained programs."""

import base64
from collections import Counter
from copy import deepcopy
import difflib
import json
from pathlib import Path
import re
import sys

from campaigns.archive import canonical, check_id, fingerprint, identity
from commerce import sensitivity
from commerce.build import ARMS, check, digest, inventory
from commerce.cases import finance, histories, m
from commerce.model import Model
from commerce.recovery import CUT
from commerce.study import census
from .build import ROOT
from .histories import steps
from .mutations import controls
from .oracle import Group
from .qualification import application, truth
from .recovery import migrations, races, restarts
from .review import Review
from .scale import outputs, owners, portfolio


def _unique(items):
    data = dict(items)
    check(len(data) == len(items), "duplicate key")
    return data


def _parse(data):
    return json.loads(data, object_pairs_hook=_unique)


def _read(path):
    return _parse(path.read_bytes())


def _equal(actual, expected, where):
    check(canonical(actual) == canonical(expected), str(where))


def _answers(seq):
    other = Review()
    expected = outputs(seq)
    _equal([other.execute(c) for c in seq], expected, "recovery models")
    return expected


def _plans():
    """Generate each complete history once, independent of arm and peer."""
    for name, before, operation, after in restarts():
        seq, [cmd], probes = map(steps, (before, operation, after))
        for point in CUT:
            history = seq
            if point != "contact":
                history = seq + [cmd if point == "after" else dict(cmd, Fault="lost")]
            rows = _answers(history + probes)
            yield (
                name + "-" + point,
                [
                    (seq, rows[: len(seq)]),
                    ([dict(cmd, Cut=point)], []),
                    (probes, rows[len(history) :]),
                ],
                None,
            )
    for name, before, upgrade, after, tail in migrations():
        seq = [dict(c, Format=1) for c in steps(before)]
        [cmd] = steps(upgrade)
        probes = steps(after)
        reads = [dict(c, Format=1) for c in probes] + [cmd] + probes + steps(tail)
        for point in ("prepared", "after"):
            history = seq + ([cmd] if point == "after" else [])
            rows = _answers(history + reads)
            yield (
                name + "-" + point,
                [
                    (seq, rows[: len(seq)]),
                    ([dict(cmd, Cut=point)], []),
                    *(
                        ([c], [r])
                        for c, r in zip(reads, rows[len(history) :], strict=True)
                    ),
                ],
                name,
            )


def _events(path, count, concurrent=False):
    raw = path.read_bytes()
    calls = [_parse(line) for line in raw.splitlines()]
    check(
        len(calls) == count and raw == b"".join(canonical(c) + b"\n" for c in calls),
        path,
    )
    for i, call in enumerate(calls):
        check(
            set(call)
            == {"commands", "exit", "finish", "pid", "start", "stderr", "stdout"},
            path,
        )
        check(
            all(
                type(call[k]) is int and call[k] > 0 for k in ("pid", "start", "finish")
            ),
            path,
        )
        check(call["start"] < call["finish"] and call["stderr"] == "", path)
        for j, prior in enumerate(calls[:i]):
            if concurrent and (j, i) == (1, 2):
                check(
                    prior["pid"] != call["pid"]
                    and min(prior["finish"], call["finish"])
                    > max(prior["start"], call["start"]),
                    path,
                )
            else:
                check(prior["finish"] <= call["start"], path)
        stream = call["stdout"]
        check(isinstance(stream, str) and (not stream or stream.endswith("\n")), path)
        call["rows"] = [_parse(line) for line in stream.splitlines()]
    return calls, identity(raw)


def _reply(event, commands, case):
    _equal(event["commands"], commands, case)
    code = CUT.get(commands[0].get("Cut"), 0)
    _equal(event["exit"], code, case)
    rows = event["rows"]
    check(len(rows) == (0 if code else len(commands)), case)
    return rows


def _race(name, before, actions, after, calls, reported):
    seq, pair, probes = map(steps, (before, actions, after))
    _equal(_reply(calls[0], seq, name), _answers(seq), name)
    orders = [(0, 1), (1, 0)]
    schedules = {}
    for order in orders:
        schedule = seq + [pair[j] for j in order] + probes
        answers = _answers(schedule)[len(seq) :]
        schedules[order] = [answers[j] for j in order] + [answers[2:]]
    # The log is in append order. Identical commands have no retained
    # contender index, so test both assignments against the claimed orders.
    for assignment in orders:
        writers = [calls[j + 1] for j in assignment]
        if canonical([w["commands"] for w in writers]) != canonical(
            [[c] for c in pair]
        ):
            continue
        observed = [_reply(w, [c], name)[0] for w, c in zip(writers, pair, strict=True)]
        observed.append(_reply(calls[3], probes, name))
        legal = [
            order
            for order, rows in schedules.items()
            if canonical(observed) == canonical(rows)
        ]
        if legal and canonical(legal) == canonical(reported):
            return
    raise ValueError(("no matching serialization", name))


def _migration(folder, case, name):
    pair = _read(folder / (case + ".json"))
    stored = _read(folder / case / (name + ".json"))
    revision = stored["Revision"]
    check(type(revision) is int and 2 <= revision < 2**64, case)
    payload = base64.b64decode(stored["Payload"], validate=True)
    checksum = identity(f"{name}/2/{revision}/".encode() + payload)
    _equal(
        stored,
        dict(Format=2, Revision=revision, Payload=stored["Payload"], Digest=checksum),
        case,
    )
    before = check_id(pair["before"])
    check(before != identity(payload), case)
    _equal(pair, dict(before=before, after=identity(payload)), case)
    return fingerprint([pair, stored])


def _recover(folder, binary, plans):
    report = _read(folder / "record.json")
    check(
        set(report) == {"events", "binary", "backends"} and report["binary"] == binary,
        folder,
    )
    check(set(report["backends"]) == {"register", "journal"}, folder)
    pins = {}
    upgrades = {}
    count = 0
    for peer, claimed in report["backends"].items():
        home = folder / peer
        check(set(claimed) == {args[0] for args in races()}, home)
        for case, plan, migration in plans:
            events, pins[peer + "/" + case + ".jsonl"] = _events(
                home / (case + ".jsonl"), len(plan)
            )
            for event, (seq, expected) in zip(events, plan, strict=True):
                _equal(_reply(event, seq, case), expected, case)
            count += len(events)
            if migration:
                key = _migration(home, case, migration)
                check(upgrades.setdefault(migration, key) == key, case)
        for args in races():
            name = args[0]
            events, pins[peer + "/" + name + ".jsonl"] = _events(
                home / (name + ".jsonl"), 4, True
            )
            _race(*args, events, claimed[name])
            count += len(events)
    check(
        {p.relative_to(folder).as_posix() for p in folder.glob("*/*.jsonl")}
        == set(pins),
        folder,
    )
    _equal(report["events"], pins, folder)
    return dict(
        record=digest(folder / "record.json"),
        histories=len(pins),
        processes=count,
        migrations=upgrades,
    )


def _mutants(folder, arm, build, cases, observations):
    report = _read(folder / "report.json")
    sites = list(controls(arm))
    check(set(report) == {s[1] for s in sites}, folder)
    baseline = {
        k.removeprefix("network/"): v
        for k, v in build["files"].items()
        if k.startswith("network/")
    }
    check(inventory(folder / "network") == baseline, folder)
    products = set()
    for family, name, path, pattern, replacement, group in sites:
        text = (folder / "network" / path).read_bytes().decode()
        edited, n = re.subn(pattern, replacement, text)
        check(n == 1 and edited != text, path)
        diff = "".join(
            difflib.unified_diff(
                text.splitlines(True),
                edited.splitlines(True),
                fromfile=path,
                tofile=path,
            )
        )
        item = report[name]
        replies = item["observed"]
        expected = cases[group]
        for row in replies:
            check(
                set(row) == {"Code", "Rows"}
                and isinstance(row["Code"], str)
                and (row["Rows"] is None or isinstance(row["Rows"], dict)),
                name,
            )
        differences = [
            j
            for j, (x, y) in enumerate(zip(replies, expected, strict=True))
            if canonical(x) != canonical(y)
        ]
        check(bool(differences) == (family != "valid"), name)
        check(
            observations.setdefault(name, fingerprint(replies)) == fingerprint(replies),
            name,
        )
        product = check_id(item["binary"])
        check(
            (family == "valid" or product != build["products"]["network.exe"])
            and product not in products,
            name,
        )
        products.add(product)
        elapsed = item["seconds"]
        check(type(elapsed) in (float, int) and elapsed > 0, name)
        _equal(
            item,
            dict(
                family=family,
                path=path,
                diff=diff,
                group=group,
                observed=replies,
                verdict="rejected" if differences else "accepted",
                index=differences[0] if differences else None,
                binary=product,
                seconds=elapsed,
            ),
            name,
        )
    check(report[sites[-1][1]]["binary"] == digest(folder / "candidate.exe"), folder)
    return dict(report=digest(folder / "report.json"), controls=len(sites))


class _Network(Model):
    def call(self, c, service, op, **kwargs):
        self.contacts.append(">" + service + "." + op)
        return super().call(c, service, op, **kwargs)


class _Group(Group):
    def __init__(self):
        super().__init__()
        self.network = _Network()

    def _step(self, c, origin):
        if origin:
            self.network.contacts.append(">" + c.Service + "." + c.Op)
        return super()._step(c, origin)

    def sample(self, cmd):
        self.network.contacts = []
        # The wire records the attempted route before suppressing delivery.
        # A lost reply on a private fork identifies that provider without
        # committing anything in the offline history.
        model = self
        if cmd.get("Fault") == "offline" and cmd["Service"] in self.services:
            model = deepcopy(self)
            model.execute(dict(cmd, Fault="lost"))
        reply = self.execute(cmd)
        return cmd, reply, model.network.contacts


def _routes():
    sequences = dict(histories())
    sequences["contrast"] = finance() + [m("balance"), m("balance", "other")]
    sequences.update(("group-" + name, seq) for name, seq in portfolio())
    result = {}
    for name, seq in sequences.items():
        model = _Group()
        review = Review()
        samples = [model.sample(c) for c in seq]
        _equal([r for _, r, _ in samples], [review.execute(c) for c in seq], name)
        result[name] = samples
    return result


def _sites(build, folder, files):
    # Remove just the instrumentation from the retained copy, checking each
    # marker against the source line where its Go function starts.
    src = folder / "source"
    check(
        {p.relative_to(src).as_posix() for p in src.rglob("*") if p.is_file()}
        == {k for k in files if not k.endswith(".json")},
        folder,
    )
    labels = {}
    marker = re.compile(rb'println\("([^"]+:[0-9]+:\w+)"\);')
    for path in files:
        if path.endswith(".json"):
            continue
        original = (build / "source" / path).read_bytes()
        data = (src / path).read_bytes()
        if path == "network/wire/server.go":
            expected = (
                original.replace(b"\r\n", b"\n")
                .replace(b"var e envelope", b'var e envelope\nprintln("@")')
                .replace(b"called = true", b'called = true\nprintln(">"+to+"."+c.Op)')
            )
            check(data == expected, path)
        elif path.endswith(".go") and not path.startswith("network/wire/"):
            check(marker.sub(b"", data) == original, path)
            lines = original.decode().splitlines()
            for match in marker.finditer(data):
                check(data[match.start() - 1 : match.start()] == b"{", path)
                label = match[1].decode()
                name, line, func = label.split(":")
                check(
                    name == path.split("/", 1)[1] and 0 < int(line) <= len(lines), path
                )
                declaration = lines[int(line) - 1]
                check(
                    "func" in declaration
                    and (func == "closure" or func in declaration),
                    label,
                )
                if path.startswith("network/") and not path.endswith("_test.go"):
                    labels[label] = path
        else:
            check(data == original, path)
    return labels


def _study(build, folder, record, expected):
    inventory_path = folder / "inventory.json"
    route_path = folder / "routes.json"
    data = _read(route_path)
    stats = _read(inventory_path)
    check(set(data) == set(expected), folder)
    labels = _sites(build, folder, record["files"])
    counts = Counter()
    owned = owners()
    interactions = {}
    for name, rows in data.items():
        for j, (row, (cmd, result, targets)) in enumerate(
            zip(rows, expected[name], strict=True)
        ):
            visits = row["visits"]
            where = (name, j)
            check(
                isinstance(visits, list) and (visits or result["Code"] == "forbidden"),
                where,
            )
            _equal(row, dict(command=cmd, result=result, visits=visits), where)
            check(sensitivity.contacts(row) == targets, where)
            for site in visits:
                if not site.startswith(">"):
                    check(site in labels, where)
                    counts[labels[site]] += 1
            if name.startswith("group-"):
                key = cmd["Service"] + "." + cmd["Op"]
                check(len(targets) <= 1, where)
                if key in owned and targets:
                    interactions.setdefault(key + targets[0], [name, j])
    for path, item in stats.items():
        if path.startswith("network/"):
            _equal(item["entries"], counts[path], path)
    for provider in (
        "charter.sign",
        "switchboard.commit",
        "bureau.receive",
        "warehouse.dispatch",
        "treasury.wire",
        "project.certificate",
        "outage.finding",
        "metering.consumption",
    ):
        check(any(key.endswith(">" + provider) for key in interactions), provider)
    _equal(
        _read(folder / "contrasts.json"),
        dict(
            contrasts=sensitivity.contrasts(data),
            source=record["source"],
            raw=digest(route_path),
            probe=digest(folder / "network.exe"),
            inventory=digest(inventory_path),
        ),
        folder,
    )
    host = {"network/" + p.name for p in (ROOT / "host").glob("*.go")}
    return dict(
        census(build, folder, extension=owned, common=host), contacts=interactions
    )


def _linux(build, folder, manifests):
    report = _read(folder / "linux" / "report.json")
    check(re.fullmatch(r"sha256:[0-9a-f]{64}", report["image"]), folder)
    # qualification.write sorts history names before linux() enumerates them.
    cases = truth()
    check((folder / "truth.json").read_bytes() == canonical(cases), "Linux input drift")
    rows = [r for key in sorted(cases) for r in cases[key][1]]
    histories = {}
    for arm in ARMS:
        binary = digest(build / arm / "network")
        check(binary == manifests[arm]["products"]["network"], arm)
        data = (folder / "linux" / (arm + ".jsonl")).read_bytes()
        check(data.endswith(b"\n"), arm)
        _equal([_parse(line) for line in data.splitlines()], rows, arm)
        histories[arm] = dict(
            binary=binary, history=identity(data), observations=len(rows)
        )
    _equal(report, dict(image=report["image"], arms=histories), folder)
    return dict(
        report=digest(folder / "linux" / "report.json"),
        image=report["image"],
        histories=len(cases),
        observations_per_arm=len(rows),
        truth=digest(folder / "truth.json"),
    )


def replay(root: Path) -> dict:
    build = root / "final"
    tracking = root / "tracking"
    plans = list(_plans())
    expected = _routes()
    cases = {
        k.removeprefix("group-"): [r for _, r, _ in samples]
        for k, samples in expected.items()
        if k.startswith("group-")
    }
    observations = {}
    studies = {}
    manifests = {}
    arms = {}
    for arm in ARMS:
        _, record = application(build, arm)
        manifests[arm] = record
        binary = record["products"]["network.exe"]
        recovery = _recover(root / "restart-serialized" / arm, binary, plans)
        mutants = _mutants(root / "controls" / arm, arm, record, cases, observations)
        studies[arm] = _study(build / arm, tracking / arm, record, expected)
        arms[arm] = dict(
            source=record["source"],
            binary=binary,
            recovery=recovery,
            mutations=mutants,
            contrasts=digest(tracking / arm / "contrasts.json"),
        )
    _equal(
        _read(tracking / "study.json"),
        dict(identity="group/1", arms=studies, responsibilities=owners()),
        tracking,
    )
    return dict(
        schema="group-evidence/1",
        arms=arms,
        linux=_linux(build, root / "accepted", manifests),
        study=digest(tracking / "study.json"),
        probe=digest(tracking / "probe.exe"),
        routes_per_arm=sum(map(len, expected.values())),
    )


if __name__ == "__main__":
    print(json.dumps(replay(Path(sys.argv[1])), sort_keys=True, indent=2))
