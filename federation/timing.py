"""Business interlocks across independently advancing systems.

For each hazard, move an attempt ahead of its prerequisite while keeping
the original retry in place. Check rejection, no consumed identity, and
the same successful downstream results. No inventory of unused inputs.
"""

from commerce.build import check
from .histories import steps
from .oracle import Group
from .closing import CONTRACT, PACK
from .registry_cases import ACCOUNT, VAULT
from .attendance import PAY, WORK
from .delivery import SETUP, EARN, FIXED, RIGHTS
from .histories import POST
from .distribution import DISPATCH
from .incidents import START, works, CASCADE, POLICY
from .utilities import METER, DIRECTIONAL, PROCURE


def reorder(name, script, pairs):
    source = steps(script)
    cases = []
    trace = {}
    model = Group()
    reference = Group()
    emitted = set()
    for j, cmd in enumerate(source):
        for anchor, event in pairs:
            if (anchor, event) in emitted or cmd != steps(anchor)[0]:
                continue
            early = steps(event)[0]
            if early not in source[j + 1 :]:
                continue
            emitted.add((anchor, event))
            result = model.execute(early)
            check(
                result["Code"] not in {"ok", "missing", "deferred"},
                (name, anchor, event, result),
            )
            trace[len(cases)] = (early, result["Code"])
            cases.append(early)
        check(model.execute(cmd) == reference.execute(cmd), (name, j, cmd))
        cases.append(cmd)
    check(len(trace) == len(pairs), (name, set(pairs) - emitted))
    return "premature-" + name, cases, trace


def hazards():
    yield reorder(
        "books",
        CONTRACT + PACK,
        [
            (
                "recognition split b Ref=R Amount=6 Day=1 Units=2 Kind=point",
                "recognition authorize R Key=rec Actor=controller",
            ),
            (
                "recognition authorize R Key=rec Actor=controller Fault=lost",
                "recognition cut c Day=2",
            ),
            ("recognition advance Day=4", "recognition deliver b Day=2"),
            (
                "consolidation member M Ref=G Key=bx Amount=10000",
                "consolidation open P Ref=G Key=c Actor=prep",
            ),
            (
                "consolidation classify P Ref=E",
                "consolidation match P Ref=E Key=N Amount=60 Actor=clerk",
            ),
            (
                "consolidation match P Ref=E Key=N Amount=60 Actor=clerk",
                "consolidation contest P Ref=E",
            ),
            (
                "consolidation resolve P Ref=E Actor=chief",
                "consolidation certify P Ref=attest Actor=chief",
            ),
            (
                "consolidation certify P Ref=attest Actor=chief Fault=lost",
                "consolidation release P Day=5",
            ),
        ],
    )

    yield reorder(
        "statutory",
        POST + WORK + PAY + ACCOUNT + VAULT,
        [
            ("roster offer S Ref=W", "roster publish S Actor=boss"),
            (
                "roster skill Cert Ref=W Kind=load Day=10",
                "roster approve S Ref=employ Actor=boss",
            ),
            ("payroll unblock worker", "payroll submit A"),
            ("payroll submit A", "payroll authorize A Site=X Ref=send Actor=pay"),
            (
                "payroll authorize A Site=X Ref=send Actor=pay",
                "payroll release pay Ref=A Key=worker Amount=200",
            ),
            (
                "filing include a Ref=original Kind=wages Key=A",
                "filing sign original Ref=report Actor=officer",
            ),
            ("filing modernize vault", "filing send original"),
            ("filing sign original Ref=report Actor=officer", "filing poll original"),
            (
                "disclosure review see Actor=keeper",
                "disclosure sign see Ref=auth Actor=auditor",
            ),
            (
                "disclosure sign see Ref=auth Actor=auditor",
                "disclosure view ticket Ref=see Actor=reader",
            ),
            ("disclosure release H Actor=court", "disclosure erase doc Actor=judge"),
        ],
    )

    yield reorder(
        "delivery",
        POST + WORK + RIGHTS + SETUP + EARN + FIXED,
        [
            ("project freeze P Day=1", "project release P Actor=buyer Ref=buy"),
            (
                "project release P Actor=buyer Ref=buy Fault=lost",
                "project start prep Actor=lead",
            ),
            ("project start prep Actor=lead", "project post a Ref=prep Key=S"),
            (
                "project update prep Units=62 Actor=lead",
                "project check prep Actor=qc Kind=pass",
            ),
            ("project advance Day=3", "project start ship Actor=clerk"),
            (
                "project check sign Actor=qc Kind=pass",
                "assets acquire A Ref=P Actor=owner",
            ),
            ("assets activate A Actor=buyer Key=buy Fault=lost", "assets charge cover"),
        ],
    )
    yield reorder(
        "transport",
        DISPATCH,
        [
            ("customs lift EU", "customs inspect D Actor=agent Kind=hold Amount=80"),
            (
                "customs inspect D Actor=agent Kind=hold Amount=80",
                "customs appeal D Actor=broker",
            ),
            ("customs appeal D Actor=broker", "customs decide D Actor=third Amount=45"),
            (
                "customs authorize D Key=inspect Actor=officer Fault=lost",
                "customs permit P Ref=I Units=8",
            ),
            ("customs consign P", "customs finish D"),
            ("transit validate batch", "transit admit batch"),
            ("transit advance Day=2", "transit reserve load"),
            ("transit reserve load Fault=lost", "transit depart load"),
            ("transit depart load", "transit dispatch load"),
            ("transit advance Day=4", "transit survey load Actor=inspector Amount=10"),
        ],
    )

    yield reorder(
        "liability",
        START + works(1) + works(2) + works(3) + CASCADE + POLICY,
        [
            ("outage triage B Actor=head Units=2", "outage dispatch B Ref=W Key=e"),
            ("outage triage A Actor=head Units=1", "outage restore A Ref=W Amount=30"),
            (
                "outage restore B Ref=W Amount=70",
                "outage verify B Actor=lead Kind=pass",
            ),
            (
                "cover bind C Actor=buyer Ref=buy Day=2 Fault=lost",
                "cover notify b Ref=C Key=B Actor=local",
            ),
            (
                "cover adjust b Actor=agent Amount=400",
                "cover respond b Actor=local Kind=object",
            ),
            (
                "cover respond b Actor=local Kind=object",
                "cover arbitrate b Actor=panel Kind=revise",
            ),
            (
                "cover respond b Actor=local Kind=agree",
                "cover authorize b Actor=checker Ref=loss",
            ),
            (
                "cover authorize b Actor=checker Ref=loss Fault=lost",
                "cover apply b Ref=W",
            ),
        ],
    )
    yield reorder(
        "energy",
        METER + "metering upgrade M Actor=ops\n" + DIRECTIONAL + PROCURE,
        [
            ("metering validate high Actor=review", "metering seal first Actor=review"),
            (
                "grid bid b Ref=R Actor=company Units=10 Amount=10",
                "grid confirm R Actor=buyer Ref=buy",
            ),
            (
                "grid confirm R Actor=buyer Ref=buy Fault=lost",
                "grid allocate p Ref=R Key=first",
            ),
            ("grid allocate l Ref=R Key=first", "grid countersign R Actor=chair"),
            ("grid approve y Actor=chair", "grid settle y Ref=W"),
        ],
    )
