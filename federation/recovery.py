"""Process-termination and simultaneous-writer controls for group commerce."""

import base64
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import sys
from threading import Barrier, Lock

from campaigns.archive import canonical, identity
from commerce.build import ARMS, check, digest
from commerce.recovery import process
from .histories import steps, HOLD, POST, PENDING, ACCOUNTS
from .closing import CONTRACT
from .scale import outputs
from .incidents import START, works, CASCADE, POLICY
from .utilities import METER, LEGACY, DIRECTIONAL, PROCURE
from .attendance import WORK, PAY
from .distribution import IMPORT, DISPATCH
from .registry_cases import ACCOUNT, VAULT
from .delivery import RIGHTS, SETUP, EARN, FIXED


def events(binary, home, name, backend):
    home.mkdir(parents=True)
    # Only the recorder is serialized. Contending processes run before the lock.
    recording = Lock()

    def apply(seq, exit_code=0, barrier=None):
        record = process(binary, home, backend, seq, barrier)
        check(record["exit"] == exit_code and not record["stderr"], (name, record))
        record["commands"] = seq
        with recording, (home.parent / (name + ".jsonl")).open("ab") as f:
            f.write(canonical(record) + b"\n")
        return [json.loads(line) for line in record["stdout"].splitlines()]

    return apply


def restarts():
    yield (
        "sign",
        HOLD,
        "treasury approve W",
        """
charter receipt W Key=treasury
treasury wire W
treasury approve W
charter usage X
treasury wire W
""",
    )
    yield (
        "commit",
        PENDING,
        "treasury transmit W",
        """
switchboard record W
treasury reconcile W
treasury locate W
treasury wire W
treasury transmit W
treasury settle W
treasury balance
""",
    )
    yield (
        "compensate",
        POST
        + """
treasury dispute W Actor=arbiter
treasury recall W
""",
        "treasury compensate W",
        """
switchboard record W
treasury balance
treasury wire W
treasury compensate W
treasury position cash
treasury position local
treasury route fx
""",
    )
    yield (
        "unload",
        IMPORT.split("customs unload P Fault")[0],
        "customs unload P",
        """
warehouse stock Site=yard SKU=fuel
customs delivery P
customs unload P
customs finish D
customs summary firm
warehouse stock Site=yard SKU=fuel
""",
    )
    yield (
        "shipping",
        DISPATCH.split("transit dispatch load Fault")[0],
        "transit dispatch load",
        """
warehouse stock Site=yard SKU=fuel
warehouse reservation T~load
transit shipment load
transit dispatch load
transit batch batch
transit authority right
transit shipment load
""",
    )
    yield (
        "attendance",
        POST + WORK.split("roster approve S")[0],
        "roster approve S Ref=employ Actor=boss",
        """
charter receipt S Key=roster
roster time S
roster record S
roster approve S Ref=employ Actor=boss
roster record S
"""
        + PAY,
    )
    yield (
        "submission",
        POST + WORK + PAY + ACCOUNT.split("filing send original")[0],
        "filing send original",
        """
bureau inspect original
filing filing original
filing send original
bureau accept original
filing poll original
filing effective vault Day=1
"""
        + VAULT,
    )
    yield (
        "delivery",
        POST + WORK + RIGHTS + SETUP.split("project release P")[0],
        "project release P Actor=buyer Ref=buy",
        """
charter receipt P Key=project
project project P
project release P Actor=buyer Ref=buy
project start prep Actor=lead
project activity prep
""",
    )
    yield (
        "commission",
        POST
        + WORK
        + RIGHTS
        + SETUP
        + EARN
        + FIXED.split("assets activate A Actor=buyer Key=buy Fault")[0],
        "assets activate A Actor=buyer Key=buy",
        """
assets register A
charter receipt A Key=assets
assets activate A Actor=buyer Key=buy
assets charge shell
assets part shell
assets schedule shell
""",
    )

    yield (
        "indemnity",
        START
        + works(1)
        + works(2)
        + works(3)
        + CASCADE
        + POLICY.split("cover authorize b")[0],
        "cover authorize b Actor=checker Ref=loss",
        """
charter receipt p/b Key=cover
cover claim b
cover authorize b Actor=checker Ref=loss
treasury accept W Key=recv Actor=receive
cover apply b Ref=W
cover exposure C
""",
    )
    yield (
        "contracting",
        METER
        + "metering upgrade M Actor=ops\n"
        + DIRECTIONAL
        + PROCURE.split("grid confirm R")[0],
        "grid confirm R Actor=buyer Ref=buy",
        """
charter receipt R Key=grid
grid round R
grid confirm R Actor=buyer Ref=buy
grid allocate l Ref=R Key=first
grid reconcile R Actor=trader Amount=15 Tax=2
grid balance R
""",
    )


def restart(binary, dest, backend, name, before, operation, after):
    seq = steps(before)
    cmd = steps(operation)[0]
    resume = steps(after)
    for point, code in (
        ("contact", 71),
        ("peer", 72),
        ("before", 73),
        ("prepared", 74),
        ("after", 75),
    ):
        case = name + "-" + point
        apply = events(binary, dest / case, case, backend)
        check(apply(seq) == outputs(seq), case)
        check(not apply([dict(cmd, Cut=point)], code), case)
        # Failure before installation leaves only a remote commit. Model
        # that with a lost reply, preserving the original caller state.
        if point == "after":
            seq_at_restart = seq + [cmd]
        elif point == "contact":
            seq_at_restart = seq
        else:
            seq_at_restart = seq + [dict(cmd, Fault="lost")]
        expected = outputs(seq_at_restart + resume)[len(seq_at_restart) :]
        got = apply(resume)
        check(got == expected, (case, got, expected))


def migrations():
    yield (
        "charter",
        HOLD + "treasury approve W\n",
        "charter upgrade",
        """
charter permit send
charter terms send
charter audit send
charter generation
""",
        """
charter sponsor junior Ref=send Actor=junior Key=pay Amount=100 Day=2 Units=1
charter permit junior
charter terms junior
""",
    )
    yield (
        "recognition",
        CONTRACT.split("recognition migrate")[0],
        "recognition migrate",
        """
recognition period c
recognition line b Version=1
recognition calendar
recognition revision R
recognition movement E
""",
        """
recognition calculate F Ref=c Key=b
recognition seal c
recognition position R
recognition roll c
""",
    )

    yield ("metering", METER, "metering upgrade M Actor=ops", LEGACY, DIRECTIONAL)


def migrate(binary, dest, backend, name, before, upgrade, after, tail):
    seq = [dict(c, Format=1) for c in steps(before)]
    cmd = steps(upgrade)[0]
    probes = steps(after)
    for point, exit_code in (("prepared", 74), ("after", 75)):
        case = name + "-" + point
        home = dest / case
        apply = events(binary, home, case, backend)
        check(apply(seq) == outputs(seq), case)
        stored = home / (name + ".json")
        initial = json.loads(stored.read_bytes())
        check(initial["Format"] == 1, case)
        check(not apply([dict(cmd, Cut=point)], exit_code), case)
        interrupted = json.loads(stored.read_bytes())
        check((initial == interrupted) == (point == "prepared"), case)
        history = seq + ([cmd] if point == "after" else [])
        # Every single request is served by a new process, including old
        # clients while upgrading. Check both directions of the version line.
        for c in [dict(v, Format=1) for v in probes] + [cmd] + probes + steps(tail):
            history.append(c)
            got = apply([c])[0]
            if c == cmd:
                upgraded = json.loads(stored.read_bytes())
                check(upgraded["Payload"] != initial["Payload"], case)
            want = outputs(history)[-1]
            check(got == want, (case, c, got, want))
        final = json.loads(stored.read_bytes())
        check(final["Format"] == 2 and final["Payload"] != initial["Payload"], case)
        payload = base64.b64decode(final["Payload"], validate=True)
        return_record = dict(
            before=identity(base64.b64decode(initial["Payload"])),
            after=identity(payload),
        )
        (home.parent / (case + ".json")).write_bytes(canonical(return_record))


def races():
    yield (
        "quota",
        ACCOUNTS
        + """
treasury deposit boost Ref=cash Amount=100
treasury draft A Ref=fx Amount=300 Day=2 Actor=m
treasury draft B Ref=fx Amount=300 Day=2 Actor=m
""",
        """
treasury reserve A Key=send Actor=pay
treasury reserve B Key=send Actor=pay
""",
        """
treasury wire A
treasury wire B
treasury position cash
treasury route fx
""",
    )
    yield (
        "duplication",
        PENDING,
        """
treasury transmit W
treasury transmit W
""",
        """
treasury wire W
switchboard statement
treasury settle W
treasury balance
""",
    )
    yield (
        "vintage",
        HOLD,
        """
charter upgrade
treasury approve W
""",
        """
charter generation
charter terms send
charter audit send
treasury wire W
""",
    )
    yield (
        "amendment",
        POST + WORK + PAY + ACCOUNT,
        """
filing amend x Ref=original Actor=clerk
filing amend y Ref=original Actor=alt
""",
        """
filing filing x
filing filing y
filing chain original
filing effective vault Day=1
""",
    )
    yield (
        "sequence",
        POST + WORK + RIGHTS + SETUP.split("project decide big")[0],
        """
project change left Ref=prep Actor=pm Amount=125
project change right Ref=prep Actor=pm Amount=130
""",
        """
project decide left Actor=chief Kind=accept
project decide right Actor=chief Kind=accept
project activity prep
""",
    )
    yield (
        "segregation",
        POST
        + WORK
        + RIGHTS
        + SETUP.split("project decide big")[0]
        + """
project change left Ref=prep Actor=pm Amount=125
project change right Ref=prep Actor=pm Amount=130
""",
        """
project decide left Actor=chief Kind=accept
project decide right Actor=chief Kind=accept
""",
        """
project variation left
project variation right
project activity prep
project project P
""",
    )
    yield (
        "assessment",
        POST + WORK + RIGHTS + SETUP + EARN + FIXED.split("assets schedule shell")[0],
        """
assets charge shell
assets assess cut Ref=shell Actor=owner Amount=200 Units=3
""",
        """
assets part shell
assets assessment cut
assets detail shell Day=1
assets schedule shell
""",
    )

    yield (
        "conversion",
        METER,
        """
metering reconnect M
metering upgrade M Actor=ops
""",
        LEGACY
        + """
metering packet delayed Ref=M Day=5 Amount=2 Tax=76 Version=2
metering reading delayed
""",
    )
    yield (
        "allocation",
        METER + PROCURE.split("grid bid b")[0],
        """
grid clear R Actor=trader
grid bid b Ref=R Actor=company Units=10 Amount=10
""",
        """
grid round R
grid book R
grid award b
""",
    )


def race(binary, dest, backend, name, before, actions, after):
    seq = steps(before)
    pair = steps(actions)
    probes = steps(after)
    apply = events(binary, dest / name, name, backend)
    check(apply(seq) == outputs(seq), name)
    gate = Barrier(2)
    with ThreadPoolExecutor(2) as pool:
        actual = list(pool.map(lambda c: apply([c], barrier=gate)[0], pair))
    events_path = dest / (name + ".jsonl")
    writers = [json.loads(line) for line in events_path.read_bytes().splitlines()[1:]]
    check(
        len(writers) == 2 and len({w["pid"] for w in writers}) == 2,
        "independent contenders",
    )
    check(
        min(w["finish"] for w in writers) > max(w["start"] for w in writers),
        "contenders did not overlap",
    )
    observed = apply(probes)
    legal = []
    for order in [(0, 1), (1, 0)]:
        schedule = seq + [pair[j] for j in order] + probes
        answers = outputs(schedule)[len(seq) :]
        if actual == [answers[j] for j in order] and answers[2:] == observed:
            legal.append(order)
    check(legal, (name, actual, observed))
    return legal


def challenge(binary, root):
    record = {"binary": digest(binary), "backends": {}}
    for backend in ("register", "journal"):
        folder = root / backend
        for args in restarts():
            restart(binary, folder, backend, *args)
        for args in migrations():
            migrate(binary, folder, backend, *args)
        record["backends"][backend] = {
            args[0]: race(binary, folder, backend, *args) for args in races()
        }
    record["events"] = {
        p.relative_to(root).as_posix(): digest(p) for p in root.glob("*/*.jsonl")
    }
    (root / "record.json").write_bytes(canonical(record))
    print(root.name, len(record["events"]), flush=True)


if __name__ == "__main__":
    src, dest = (Path(v).absolute() for v in sys.argv[1:3])
    with ThreadPoolExecutor(4) as pool:
        list(
            pool.map(
                lambda arm: challenge(src / arm / "network.exe", dest / arm),
                sys.argv[3:] or ARMS,
            )
        )
