"""Public qualification histories. One statement per line, named fields only."""

from .oracle import Request
from dataclasses import asdict


def steps(script):
    result = []
    for line in script.splitlines():
        line = line.partition("#")[0].strip()
        if not line:
            continue
        service, op, *args = line.split()
        props = {}
        for token in args:
            if "=" not in token:
                k, v = "ID", token
            else:
                k, v = token.split("=", 1)
            if k in props:
                raise ValueError(line)
            props[k] = (
                int(v) if k in ("Amount", "Tax", "Day", "Units", "Version") else v
            )
        request = Request(service, op, **props)
        result.append({k: v for k, v in asdict(request).items() if v or k in props})
    return result


ORGANIZATION = """
charter company A Actor=alice Kind=USD
charter company B Actor=bert Kind=GBP
charter branch X Ref=A Actor=xa Amount=10000
charter branch Y Ref=B Actor=ya Amount=300
charter grant send Ref=X Actor=pay Key=xa Kind=release Amount=700 Day=4
charter grant recv Ref=Y Actor=receive Key=ya Kind=receive Amount=1000 Day=4
"""
ACCOUNTS = (
    ORGANIZATION
    + """
treasury pocket cash Ref=X Kind=ACH
treasury pocket local Ref=Y Kind=ACH
treasury corridor fx Ref=cash Key=local Amount=500 Tax=125
treasury deposit cashin Ref=cash Amount=600
"""
)
HOLD = (
    ACCOUNTS
    + """
treasury draft W Ref=fx Amount=200 Day=2 Actor=make
treasury reserve W Key=send Actor=pay
"""
)
PENDING = (
    HOLD
    + """
treasury approve W
treasury submit W
"""
)
POST = (
    PENDING
    + """
treasury transmit W
treasury settle W
"""
)
CHECK = """
treasury wire W
treasury reconcile W
treasury balance
treasury route fx
treasury position cash
treasury position local
charter audit send
charter usage X
charter receipt W Key=treasury
switchboard statement
"""


def finance():
    yield (
        "migration",
        HOLD
        + """
charter generation
charter terms send
charter sponsor sub Ref=send Actor=t Key=pay Amount=500 Day=3 Units=1
treasury approve W Fault=lost
charter receipt W Key=treasury
charter permit send
charter upgrade
charter generation
charter terms send
charter upgrade
charter sponsor sub Ref=send Actor=t Key=pay Amount=500 Day=3 Units=1
charter revoke send Actor=xa
treasury approve W
treasury cancel W
treasury draft N Ref=fx Amount=120 Day=1 Actor=make
treasury reserve N Key=sub Actor=t
treasury approve N
charter permit send
charter terms send
charter permit sub
charter audit send
charter grant more Ref=X Actor=pay Key=xa Kind=release Amount=700 Day=4
charter terms more
"""
        + CHECK,
    )
    yield (
        "return",
        POST
        + """
treasury dispute W Actor=pay
treasury dispute W Actor=clerk
treasury uphold W
treasury dispute W Actor=clerk
treasury recall W
treasury compensate W Fault=offline
treasury compensate W Fault=lost
"""
        + CHECK
        + """
treasury compensate W
treasury compensate W
"""
        + CHECK,
    )
    yield (
        "accept",
        POST
        + """
treasury accept W Key=recv Actor=receive Fault=lost
treasury accept W Key=send Actor=other
treasury accept W Key=recv Actor=receive
charter usage Y
charter audit recv
treasury dispute W Actor=clerk
"""
        + CHECK,
    )
    yield (
        "sanctions",
        PENDING
        + """
switchboard embargo ACH
treasury transmit W Fault=lost
switchboard lift ACH
treasury reconcile W
treasury locate W
switchboard record W
"""
        + CHECK,
    )
    yield (
        "reconciliation",
        PENDING
        + """
treasury locate W
treasury transmit W Fault=offline
treasury transmit W Fault=lost
treasury reconcile W
treasury locate W
treasury settle W
"""
        + CHECK,
    )

    yield (
        "separation",
        ACCOUNTS
        + """
charter sign W Ref=send Actor=pay Kind=release Amount=1 Site=X Key=treasury
switchboard commit W
switchboard find W
switchboard reverse W
charter firm A
charter unit X
charter halt X
charter branch bad Ref=A Actor=alice Amount=100
charter grant stranger Ref=X Actor=pay Key=xa Kind=release Amount=1 Day=1
charter resume X
charter cap X Amount=80
treasury draft W Ref=fx Amount=200 Day=2 Actor=make
treasury reserve W Key=send Actor=make
treasury reserve W Key=send Actor=pay
treasury approve W
charter cap X Amount=200
charter appoint X Actor=pay
treasury approve W
charter appoint X Actor=boss
charter freeze A
treasury approve W
charter thaw A
treasury approve W
treasury cancel W
charter advance Day=5
charter revoke send Actor=alice
"""
        + CHECK,
    )
    yield (
        "funds",
        ACCOUNTS
        + """
treasury draft W Ref=fx Amount=400 Day=2 Actor=make
treasury draft V Ref=fx Amount=300 Day=3 Actor=make
treasury stop fx
treasury reserve W Key=send Actor=pay
treasury start fx
treasury suspend local
treasury reserve W Key=send Actor=pay
treasury reopen local
treasury reserve W Key=send Actor=pay
treasury reserve V Key=send Actor=pay
treasury deposit top Ref=cash Amount=500
treasury reserve V Key=send Actor=pay
treasury amend fx Amount=1 Tax=0
treasury amend fx Amount=700 Tax=1
treasury reserve V Key=send Actor=pay
treasury wire V
treasury advance Day=4
treasury approve W
treasury approve V
treasury cancel W
treasury cancel V
"""
        + CHECK,
    )
    yield (
        "quota",
        ACCOUNTS
        + """
charter upgrade
charter sponsor sub Ref=send Actor=t Key=pay Amount=500 Day=3 Units=1
treasury draft W Ref=fx Amount=100 Day=2 Actor=make
treasury reserve W Key=sub Actor=t
treasury approve W
treasury cancel W
treasury draft Z Ref=fx Amount=100 Day=2 Actor=make
treasury reserve Z Key=sub Actor=t
treasury approve Z
charter terms sub
charter terms send
charter audit sub
charter usage X
"""
        + CHECK,
    )
