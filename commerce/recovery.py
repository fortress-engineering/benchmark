"""Exercise the public wire through independent network.exe processes.

python -B -m commerce.recovery BUILDROOT NEW_OUT [ARM ...]
Each scenario owns fresh local storage. events.jsonl records calls in input
order, including process boundaries, crash exits and the allowed observations.
The only storage inspected directly is the common wire envelope.
"""

import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
from hashlib import sha256
import json
import os
from pathlib import Path
import subprocess
import threading
import time
import traceback


def require(ok, message):
    if not ok:
        raise AssertionError(message)


def cmd(op, id=None, **fields):
    service, _, name = op.rpartition(".")
    if id is not None:
        fields["ID"] = id
    return dict(Service=service or "merchant", Op=name, **fields)


def reply(value="ok"):
    if isinstance(value, dict):
        return dict(Code="ok", Rows=value)
    return dict(Code=value, Rows=None)


def encode(commands):
    return b"".join(json.dumps(c).encode() + b"\n" for c in commands)


def digest(data):
    return sha256(data).hexdigest()


def process(exe, cwd, bank, commands, gate=None):
    env = dict(os.environ, NETWORK_BANK=bank, GROUP_CLEARING=bank, GOTRACEBACK="single")
    with subprocess.Popen(
        [str(exe)],
        cwd=cwd,
        env=env,
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    ) as child:
        watchdog = threading.Timer(65, child.kill)
        watchdog.start()
        try:
            if gate:
                # Each live executable acknowledges its own input stream
                # before ANY contender can submit a mutating command.
                child.stdin.write(encode([cmd("probe.hello")]))
                child.stdin.flush()
                require(
                    json.loads(child.stdout.readline()) == reply("unknown"), "probe"
                )
                gate.wait(timeout=15)
            start = time.perf_counter_ns()
            out, err = child.communicate(encode(commands))
            return dict(
                pid=child.pid,
                start=start,
                finish=time.perf_counter_ns(),
                exit=child.returncode,
                stdout=out.decode(),
                stderr=err.decode(),
            )
        finally:
            watchdog.cancel()


CUT = {"contact": 71, "peer": 72, "before": 73, "prepared": 74, "after": 75}


class Trial:
    def __init__(self, exe, cwd, bank):
        self.exe, self.cwd, self.bank = exe, cwd, bank
        cwd.mkdir(parents=True)
        self.events = []
        self.count = 0

    def run(self, commands, expected=(), exit_code=0):
        result = process(self.exe, self.cwd, self.bank, commands)
        self.count += len(commands)
        self.events.append(
            dict(
                commands=commands,
                expected=expected,
                expected_exit=exit_code,
                result=result,
            )
        )
        require(result["exit"] == exit_code, (commands, result))
        if exit_code:
            require(not result["stdout"], "reply from interrupted command")
            if exit_code == 2:
                require("panic: invalid snapshot" in result["stderr"], "wrong failure")
        else:
            actual = [json.loads(line) for line in result["stdout"].splitlines()]
            require(actual == expected, (commands, expected, actual))

    def check(self, *steps, **extra):
        commands, expected = [], []
        for step in steps:
            c, answer = step if isinstance(step, tuple) else (step, "ok")
            commands.append(dict(c, **extra))
            expected.append(reply(answer))
        self.run(commands, expected)

    def crash(self, c, at):
        self.run([dict(c, Cut=at)], exit_code=CUT[at])
        if at == "prepared":
            require((self.cwd / (c["Service"] + ".stage")).is_file(), "no stage")

    def compete(self, commands, order, options):
        # Alternatives bind the original replies AND restart projections.
        self.count += len(commands)
        event = dict(order=order, commands=commands, allowed=options, results=[])
        self.events.append(event)

        def submit(c):
            return process(self.exe, self.cwd, self.bank, [c], gate)

        gate = None
        if order == "race":
            gate = threading.Barrier(len(commands))
            with ThreadPoolExecutor(len(commands)) as pool:
                results = list(pool.map(submit, commands))
        else:
            results = [None, None]
            for index in [0, 1] if order == "AB" else [1, 0]:
                results[index] = submit(commands[index])
        event["results"] = results
        if gate:
            require(len({r["pid"] for r in results}) == len(commands), "shared process")
            overlap = min(r["finish"] for r in results) - max(
                r["start"] for r in results
            )
            event["overlap_ns"] = overlap
            require(overlap > 0, "non-overlapping contender intervals")
        codes = []
        for r in results:
            require(r["exit"] == 0, r)
            actual = json.loads(r["stdout"])
            require(actual == reply(actual["Code"]), actual)
            codes.append(actual["Code"])
        if options:
            require(codes in options, (commands, codes, options))
        return codes

    def snapshot(self, service, version=2, revision=None):
        data = json.loads((self.cwd / (service + ".json")).read_bytes())
        payload = base64.b64decode(data["Payload"], validate=True)
        rev = data.get("Revision", 0)
        self.events.append(
            dict(
                snapshot=service,
                format=data["Format"],
                revision=rev,
                digest=data["Digest"],
                expected_format=version,
                expected_revision=revision,
            )
        )
        require(data["Format"] == version, (service, version))
        require(rev == 0 if version == 1 else rev > 0, rev)
        require(revision is None or revision == rev, (service, revision, rev))
        prefix = b"" if version == 1 else f"{service}/2/{rev}/".encode()
        require(digest(prefix + payload) == data["Digest"], "checksum")
        return data


def item(op, id, value, **kw):
    return cmd(op, id, **kw), {id: value}


def balance(value):
    return cmd("balance"), {"cash": value}


def stock(value, site="A"):
    return cmd("warehouse.stock", Site=site, SKU="X"), {"X": value}


def status(state):
    actors = (
        "release:Sam:Ivy:Ann" if state not in ("authorized", "docked") else "-:Sam:-:-"
    )
    return item("return", "R", f"O:A:2:100:8:{state}:{actors}")


def pay(state, posted=0, reversed_at=0):
    who = "-" if state == "held" else "Eve"
    return item(
        "payment", "F", f"refund:R:100:8:{state}:Bob:{who}:{posted}:{reversed_at}"
    )


START = [
    cmd("warehouse.site", "A", Units=10),
    cmd("order", "O", SKU="X", Units=2, Amount=100, Tax=8),
    cmd("request", "R", Ref="O", Site="A", Units=2, Actor="Sam"),
    cmd("fund", "D", Amount=100),
]
LABEL = cmd("label", "L", Ref="R", Actor="Ted")
TENDER = cmd("tender", "L")
DELIVER = cmd("carrier.deliver", "L")
TRACK = cmd("track", "L")
COLLECT = cmd("collect", "R")
INSPECT = cmd("warehouse.inspect", "R", Actor="Ivy", Kind="release")
CONFIRM = cmd("confirm", "R", Actor="Ann")
APPROVED = [*START, COLLECT, INSPECT, CONFIRM]
REFUND = cmd("refund", "F", Ref="R", Actor="Bob")
PAYOUT = cmd("payout", "P", Amount=100, Actor="Bob")
AUTHORIZE = cmd("authorize", "F", Actor="Eve")
READY = [*APPROVED, REFUND, AUTHORIZE]
SEND = cmd("send", "F")
RECONCILE = cmd("reconcile", "F")
CLOSE = cmd("close", Day=1)
AUDIT = cmd("bank.audit")
PARCEL = cmd("carrier.audit")
EFFECT = {"F": "refund:100"}
BOOKED = {"L": "R:A:2:false"}
DELIVERED = {"L": "R:A:2:true"}
HELD = balance("100:100:0:0:0:1")
POSTED = balance("0:0:0:100:8:1")
PENDING = item("warehouse.receipt", "R", "O:A:X:2:pending:-")
RELEASED = item("warehouse.receipt", "R", "O:A:X:2:release:Ivy")
MISSING = cmd("warehouse.receipt", "R"), "missing"
STATEMENT = cmd("statement", "S", Ref="F", Amount=100, Actor="Jay")
EMPTY = stock("0:0:0:0:10:open")
QUARANTINE = stock("0:0:2:0:8:open")
AVAILABLE = stock("2:0:0:0:8:open")


def duel(t, name, order):
    def attempt(a, b, ab, ba):
        outcomes = {"AB": [ab], "BA": [ba], "race": [ab, ba]}
        return t.compete([a, b], order, outcomes[order]) == ab

    if name == "funds":
        t.check(*APPROVED)
        first = attempt(REFUND, PAYOUT, ["ok", "funds"], ["funds", "ok"])
        t.check(
            HELD,
            status("reserved" if first else "approved"),
            pay("held") if first else (cmd("payment", "F"), "missing"),
            (cmd("payment", "P"), "missing")
            if first
            else item("payment", "P", "payout:-:100:0:held:Bob:-:0:0"),
            (AUDIT, {}),
        )
    elif name == "move":
        t.check(
            cmd("warehouse.site", "A", Units=10),
            cmd("warehouse.site", "B", Units=7),
            cmd("warehouse.receive", "I", Site="A", SKU="X", Units=6),
        )
        first = attempt(
            cmd("warehouse.reserve", "V", Site="A", SKU="X", Units=5),
            cmd("warehouse.move", Site="A", Ref="B", SKU="X", Units=4),
            ["ok", "shortage"],
            ["shortage", "ok"],
        )
        t.check(
            stock("6:5:0:0:4:open" if first else "2:0:0:0:8:open"),
            stock("0:0:0:0:7:open" if first else "4:0:0:0:3:open", "B"),
            item("warehouse.reservation", "V", "A:X:5:active")
            if first
            else (cmd("warehouse.reservation", "V"), "missing"),
        )
    elif name == "close":
        t.check(*READY, (dict(SEND, Fault="lost"), "deferred"), HELD, (AUDIT, EFFECT))
        first = attempt(CLOSE, RECONCILE, ["ok", "ok"], ["unmatched", "ok"])
        day = 2 if first else 1
        t.check(
            pay("settled", day),
            status("refunded"),
            balance(f"0:0:0:100:8:{day}"),
            (cmd("book", Day=1), {"1": "0:0:100:100:0"} if first else "missing"),
            STATEMENT,
            cmd("close", Day=day),
            (cmd("book", Day=day), {str(day): "100:8:0:0:0"}),
            (AUDIT, EFFECT),
        )
    elif name == "bank":
        t.check(*READY)
        attempt(
            dict(SEND, Fault="lost"),
            dict(SEND, Fault="lost"),
            ["deferred", "deferred"],
            ["deferred", "deferred"],
        )
        t.check(
            HELD,
            pay("ready"),
            (AUDIT, EFFECT),
            SEND,
            RECONCILE,
            POSTED,
            pay("settled", 1),
        )
        t.snapshot("bank", revision=1)
    elif name == "observation":
        t.check(*READY)
        attempt(
            cmd("bank.reconcile", "F", Kind="refund", Amount=100),
            SEND,
            ["unmatched", "ok"],
            ["ok", "ok"],
        )
        t.check(
            pay("settled", 1),
            POSTED,
            (AUDIT, EFFECT),
            (cmd("bank.reconcile", "F", Kind="payout", Amount=100), "disputed"),
        )
        t.snapshot("bank", revision=1)
    elif name == "dock":
        t.check(*START)
        first = attempt(COLLECT, INSPECT, ["ok", "ok"], ["ok", "missing"])
        t.check(
            status("docked"),
            RELEASED if first else PENDING,
            AVAILABLE if first else QUARANTINE,
        )
        if not first:
            t.check(INSPECT)
        t.check(CONFIRM, status("approved"), AVAILABLE)
    elif name == "carrier":
        t.check(*START, LABEL, TENDER)
        first = attempt(DELIVER, TRACK, ["ok", "ok"], ["ok", "waiting"])
        t.check(
            (PARCEL, DELIVERED),
            item("shipment", "L", "R:Ted:" + ("delivered" if first else "moving")),
            TRACK,
            COLLECT,
            PENDING,
            QUARANTINE,
        )


def crowd(t):
    t.check(
        cmd("warehouse.site", "A", Units=10),
        cmd("warehouse.receive", "I", Site="A", SKU="X", Units=8),
        Format=1,
    )
    t.snapshot("warehouse", 1)
    commands = [
        cmd("warehouse.reserve", f"V{i}", Site="A", SKU="X", Units=2) for i in range(10)
    ]
    codes = t.compete(commands, "race", [])
    require(codes.count("ok") == 4 and codes.count("shortage") == 6, codes)
    t.snapshot("warehouse", revision=5)
    t.check(
        stock("8:8:0:0:2:open"),
        *[
            item("warehouse.reservation", c["ID"], "A:X:2:active")
            if result == "ok"
            else (cmd("warehouse.reservation", c["ID"]), "missing")
            for c, result in zip(commands, codes)
        ],
    )


def interrupted(t, name, cut):
    local = cut == "after"
    remote = cut != "contact"
    if name == "send":
        t.check(*READY)
        t.crash(SEND, cut)
        t.check(
            (AUDIT, EFFECT if remote else {}),
            status("refunded" if local else "reserved"),
            pay("settled", 1) if local else pay("ready"),
            POSTED if local else HELD,
        )
        # Reconciliation never creates a missing effect. Retry the send only
        # after observing whether the independent bank had already committed.
        t.check(
            (RECONCILE, "ok" if remote else "unmatched"),
            SEND,
            (AUDIT, EFFECT),
            pay("settled", 1),
            POSTED,
            status("refunded"),
        )
        t.snapshot("bank", revision=1)
    elif name == "collect":
        t.check(*START)
        t.crash(COLLECT, cut)
        t.check(
            status("docked" if local else "authorized"),
            PENDING if remote else MISSING,
            QUARANTINE if remote else EMPTY,
        )
        if remote:
            t.check(INSPECT, cmd("warehouse.restrict", "A", Kind="frozen"))
        else:
            t.check(COLLECT, INSPECT, cmd("warehouse.restrict", "A", Kind="frozen"))
        t.check(
            COLLECT, CONFIRM, RELEASED, stock("2:0:0:0:8:frozen"), status("approved")
        )
    elif name == "tender":
        t.check(*START, LABEL)
        t.crash(TENDER, cut)
        t.check(
            (PARCEL, BOOKED if remote else {}),
            item("shipment", "L", "R:Ted:" + ("moving" if local else "planned")),
        )
        if remote:
            t.check(DELIVER)
        else:
            t.check(TENDER, DELIVER)
        t.check(
            TENDER, TRACK, (PARCEL, DELIVERED), item("shipment", "L", "R:Ted:delivered")
        )
    elif name == "inspect":
        t.check(*START, COLLECT)
        t.crash(INSPECT, cut)
        t.check(
            RELEASED if local else PENDING,
            AVAILABLE if local else QUARANTINE,
            (INSPECT, "conflict" if local else "ok"),
            CONFIRM,
            AVAILABLE,
            status("approved"),
        )
    elif name == "deliver":
        t.check(*START, LABEL, TENDER)
        t.crash(DELIVER, cut)
        t.check(
            (PARCEL, DELIVERED if local else BOOKED),
            (TRACK, "ok" if local else "waiting"),
            DELIVER,
            TRACK,
            (PARCEL, DELIVERED),
            item("shipment", "L", "R:Ted:delivered"),
        )
    elif name == "close":
        t.check(*READY, SEND, STATEMENT)
        t.crash(CLOSE, cut)
        t.check(
            balance("0:0:0:100:8:2") if local else POSTED,
            (cmd("book", Day=1), {"1": "100:8:0:0:0"} if local else "missing"),
            (CLOSE, "stale" if local else "ok"),
            (cmd("book", Day=1), {"1": "100:8:0:0:0"}),
            balance("0:0:0:100:8:2"),
        )


def fork(t, service):
    # Make distinct public histories without forging opaque state. Restore
    # only the local merchant checkpoint and keep the alternative peer effect.
    t.check(*START, LABEL)
    file = t.cwd / "merchant.json"
    checkpoint = file.read_bytes()
    if service == "bank":
        t.check(dict(PAYOUT, ID="F", Amount=99), AUTHORIZE, SEND)
    else:
        # A fresh independent merchant with the same return and label IDs.
        t.events.append(dict(remove="merchant.json", digest=digest(checkpoint)))
        file.unlink()
        t.check(
            cmd("order", "Other", SKU="X", Units=1, Amount=20),
            cmd("request", "R", Ref="Other", Site="A", Units=1, Actor="Sam"),
            *([LABEL, TENDER] if service == "carrier" else [COLLECT]),
        )
    t.events.append(dict(restore="merchant.json", checkpoint=digest(checkpoint)))
    file.write_bytes(checkpoint)
    if service == "bank":
        t.check(
            TENDER,
            DELIVER,
            TRACK,
            COLLECT,
            INSPECT,
            CONFIRM,
            REFUND,
            AUTHORIZE,
            (SEND, "disputed"),
            (RECONCILE, "disputed"),
            (AUDIT, {"F": "payout:99"}),
            HELD,
            pay("ready"),
            status("reserved"),
        )
    elif service == "carrier":
        t.check(
            (TENDER, "disputed"),
            item("shipment", "L", "R:Ted:planned"),
            (PARCEL, {"L": "R:A:1:false"}),
            (COLLECT, "waiting"),
            MISSING,
        )
    else:
        t.check(
            TENDER,
            DELIVER,
            TRACK,
            (COLLECT, "conflict"),
            status("authorized"),
            item("warehouse.receipt", "R", "Other:A:X:1:pending:-"),
            stock("0:0:1:0:9:open"),
        )


def lost(t):
    t.check(*START, LABEL)
    for c, before, after in [
        (TENDER, (PARCEL, {}), (PARCEL, BOOKED)),
        (TRACK, (PARCEL, DELIVERED), (PARCEL, DELIVERED)),
        (COLLECT, MISSING, PENDING),
        (CONFIRM, RELEASED, RELEASED),
        (SEND, (AUDIT, {}), (AUDIT, EFFECT)),
    ]:
        if c == TRACK:
            t.check(DELIVER)
        if c == CONFIRM:
            t.check(INSPECT)
        if c == SEND:
            t.check(REFUND, AUTHORIZE)
        initial = t.snapshot("merchant")
        t.check((dict(c, Fault="offline"), "deferred"), before)
        require(t.snapshot("merchant") == initial, "offline mutated merchant")
        t.check((dict(c, Fault="lost"), "deferred"), after)
        require(t.snapshot("merchant") == initial, "lost mutated merchant")
        if c == SEND:
            t.check(
                STATEMENT,
                (CLOSE, "disputed"),
                (dict(RECONCILE, Fault="lost"), "deferred"),
                HELD,
                RECONCILE,
                (CLOSE, "disputed"),
                cmd("match", "S", Actor="Ron"),
                CLOSE,
            )
        else:
            t.check(c)
    t.check(
        (AUDIT, EFFECT),
        pay("settled", 1),
        balance("0:0:0:100:8:2"),
        status("refunded"),
        (PARCEL, DELIVERED),
        RELEASED,
        AVAILABLE,
        (cmd("book", Day=1), {"1": "100:8:0:0:0"}),
    )


HISTORY = [
    *START,
    LABEL,
    TENDER,
    DELIVER,
    TRACK,
    COLLECT,
    INSPECT,
    CONFIRM,
    REFUND,
    AUTHORIZE,
    SEND,
    dict(STATEMENT, Amount=99),
    cmd("correct", "S", Amount=100, Actor="Ron"),
    CLOSE,
    cmd("amend", "M", Ref="F", Day=1, Amount=-12, Actor="Ron"),
    cmd("reverse", "F", Actor="Ron"),
    cmd("close", Day=2),
]
READS = [
    status("reversed"),
    pay("reversed", 1, 2),
    balance("100:0:100:0:0:3"),
    item("line", "S", "F:99:corrected:Jay:Ron:100:1"),
    item("amendment", "M", "F:1:-12:Ron:2"),
    item("shipment", "L", "R:Ted:delivered"),
    (cmd("book", Day=1), {"1": "100:8:0:0:0"}),
    (cmd("book", Day=2), {"2": "0:0:100:0:-12"}),
    item("return", "R", "O:A:2:100:8:reversed", Version=1),
    item("payment", "F", "refund:R:100:8:reversed", Version=1),
    (cmd("book", Day=2, Version=1), {"2": "0:0:100:0"}),
    (AUDIT, EFFECT),
    (PARCEL, DELIVERED),
    RELEASED,
    AVAILABLE,
]
SERVICES = ["merchant", "warehouse", "bank", "carrier"]


def migrate(t, cut):
    t.check(*HISTORY, Format=1)
    t.check(*READS, Format=1)
    for service in SERVICES:
        t.snapshot(service, 1)
    # Rejected commands do not opportunistically upgrade storage.
    t.check((CLOSE, "stale"))
    t.snapshot("merchant", 1)
    for c in [cmd("balance"), PENDING[0], AUDIT, PARCEL]:
        t.crash(c, cut)
        t.snapshot(c["Service"], 2 if cut == "after" else 1)
    t.check(*READS)
    for service in SERVICES:
        t.snapshot(service, revision=2)
    # V1 requests can still write but must never downgrade an authority.
    t.check(
        cmd("fund", "D2", Amount=10),
        cmd("warehouse.restrict", "A", Kind="frozen"),
        cmd("payout", "P", Amount=10, Actor="Bob"),
        dict(AUTHORIZE, ID="P"),
        dict(SEND, ID="P"),
        cmd("order", "Y", SKU="X", Units=1, Amount=50),
        cmd("request", "Q", Ref="Y", Site="A", Units=1, Actor="Sam"),
        dict(LABEL, ID="Z", Ref="Q"),
        dict(TENDER, ID="Z"),
        Format=1,
    )
    for service in SERVICES:
        require(t.snapshot(service)["Revision"] > 2, "upgrade discarded")
    t.check(
        (AUDIT, dict(EFFECT, P="payout:10")),
        (PARCEL, dict(DELIVERED, Z="Q:A:1:false")),
        stock("2:0:0:0:8:frozen"),
        balance("100:0:100:10:0:3"),
        *[step for step in READS if step[0]["Op"] in ("book", "return", "payment")],
    )


def tamper(t):
    t.check(*HISTORY, Format=1)
    path = t.cwd / "merchant.json"
    for version in (1, 2):
        original = path.read_bytes()
        data = t.snapshot("merchant", version)
        corrupt = {
            "payload": dict(data, Payload="AA=="),
            "digest": dict(data, Digest="0" * 64),
        }
        if version == 2:
            corrupt.update(
                revision=dict(data, Revision=data["Revision"] + 1),
                authority=t.snapshot("warehouse"),
            )
        for mode, broken in corrupt.items():
            raw = json.dumps(broken).encode()
            t.events.append(
                dict(
                    tamper=mode,
                    version=version,
                    original=digest(original),
                    modified=digest(raw),
                )
            )
            path.write_bytes(raw)
            try:
                t.run([cmd("balance")], exit_code=2)
                require(path.read_bytes() == raw, "corrupt evidence overwritten")
            finally:
                path.write_bytes(original)
        t.check(*READS)


def scenarios():
    from .collisions import scenarios as extended

    yield from extended()
    for name in ("funds", "move", "close", "bank", "observation", "dock", "carrier"):
        for order in ("AB", "BA", "race"):
            yield f"{name}-{order}", duel, (name, order)
    yield "crowd", crowd, ()
    for name in ("send", "collect", "tender", "inspect", "deliver", "close"):
        for cut in CUT:
            if cut in ("contact", "peer") and name in ("inspect", "deliver", "close"):
                continue
            yield f"{name}-{cut}", interrupted, (name, cut)
    for service in ("bank", "warehouse", "carrier"):
        yield f"conflict-{service}", fork, (service,)
    yield "lost", lost, ()
    for cut in ("before", "prepared", "after"):
        yield f"upgrade-{cut}", migrate, (cut,)
    yield "tamper", tamper, ()


def qualify(job):
    exe, cwd, bank, name, fn, args = job
    trial = Trial(exe, cwd, bank)
    error = None
    try:
        fn(trial, *args)
    except Exception:
        error = traceback.format_exc()
        print(cwd, error, flush=True)
    receipt = cwd / "events.jsonl"
    receipt.write_text(
        "".join(json.dumps(event) + "\n" for event in trial.events), encoding="utf8"
    )
    return dict(
        arm=exe.parent.name,
        bank=bank,
        scenario=name,
        commands=trial.count,
        events_sha256=digest(receipt.read_bytes()),
        passed=error is None,
        error=error,
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("buildroot", type=Path)
    parser.add_argument("new_out", type=Path)
    parser.add_argument("arms", nargs="*")
    args = parser.parse_args()
    root = args.buildroot.resolve()
    out = args.new_out.resolve()
    arms = args.arms or sorted(p.parent.name for p in root.glob("*/network.exe"))
    require(arms and len(set(arms)) == len(arms), "supply unique arms")
    require(all(Path(a).name == a and a not in ("", ".", "..") for a in arms), arms)
    binaries = {a: root / a / "network.exe" for a in arms}
    hashes = {a: digest(exe.read_bytes()) for a, exe in binaries.items()}
    suite_sha256 = digest(Path(__file__).read_bytes())
    out.mkdir(parents=True)
    jobs = [
        (exe, out / arm / bank / name, bank, name, fn, values)
        for arm, exe in binaries.items()
        for bank in ("register", "journal")
        for name, fn, values in scenarios()
    ]
    with ThreadPoolExecutor(4) as pool:
        results = list(pool.map(qualify, jobs))
    failed = sum(not result["passed"] for result in results)
    summary = dict(
        cases=len(results), failed=failed, commands=sum(r["commands"] for r in results)
    )
    report = dict(
        summary=summary,
        executable_sha256=hashes,
        suite_sha256=suite_sha256,
        results=results,
    )
    (out / "report.json").write_text(json.dumps(report, indent=2), encoding="utf8")
    print(json.dumps(summary), flush=True)
    return int(failed > 0)


if __name__ == "__main__":
    raise SystemExit(main())
