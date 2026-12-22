"""Operational exposure and claims resolution with independent ledgers."""

from .histories import steps, POST
from .attendance import WORK
from .delivery import RIGHTS


def works(n):
    return f"""
roster shift extra{n} Ref=plant Kind=load Day={n * 24} Units=2
roster offer extra{n} Ref=W
roster publish extra{n} Actor=boss
roster advance Day={n * 24}
roster enter extra{n} Actor=worker
roster advance Day={n * 24 + 2}
roster exit extra{n} Actor=worker
roster approve extra{n} Ref=employ Actor=boss
roster record extra{n}
project charter job{n} Site=X Actor=pm Amount=300 Day=10
project task work{n} Ref=job{n} Kind=labor Units=3 Amount=250
project freeze job{n} Day=1
project release job{n} Actor=buyer Ref=buy
project start work{n} Actor=staff
project post cost{n} Ref=work{n} Key=extra{n}
project update work{n} Units=100 Actor=staff
project check work{n} Actor=chief Kind=pass
project close job{n}
assets acquire A{n} Ref=job{n} Actor=manager
assets component p{n} Ref=A{n} Amount=222 Units=6
outage commission F{n} Ref=A{n} Actor=head Amount=50 Kind=power
assets activate A{n} Actor=buyer Key=buy
outage commission F{n} Ref=A{n} Actor=head Amount=50 Kind=power
"""


START = (
    POST
    + WORK
    + RIGHTS
    + """
roster skill e Ref=W Kind=power Day=20
charter grant loss Ref=X Actor=checker Key=xa Kind=receive Amount=1000 Day=7
"""
)

CASCADE = """
outage suspend F3
outage depend F3 Ref=F1
outage reopen F3
outage depend F3 Ref=F2
outage depend F3 Ref=F1
outage depend F2 Ref=F1
outage depend F1 Ref=F3
outage critical F1
outage report B Ref=F1 Actor=watch Kind=fire
outage impact
outage suspend F1
outage advance Day=5
outage report A Ref=F2 Actor=duty Kind=outage
outage impact
outage advance Day=8
outage isolate F3 Ref=F1
outage critical F1
outage impact
outage isolate F3 Ref=F2
outage impact
outage depend F3 Ref=F1
outage advance Day=11
outage ledger
outage facility F3
outage triage B Actor=head Units=2
outage overdue
outage dispatch B Ref=W Key=Cert
outage dispatch B Ref=W Key=e Fault=offline
outage dispatch B Ref=W Key=e
outage recall B Actor=head
outage dispatch B Ref=W Key=e
outage begin B Ref=W
outage recall B Actor=head
outage dispatch B Ref=W Key=e
outage begin B Ref=W
outage triage A Actor=head Units=1
outage dispatch A Ref=W Key=e
outage restore B Ref=W Amount=70
outage verify B Actor=lead Kind=retry
outage restore B Ref=W Amount=10
outage verify B Actor=head Kind=pass
outage verify B Actor=lead Kind=pass
outage dispatch A Ref=W Key=e
outage begin A Ref=W
outage advance Day=29
outage restore A Ref=W Amount=30
outage verify A Actor=lead Kind=pass
outage depend F3 Ref=F1
outage event A
outage finding A
outage finding B Version=1
outage ledger
"""

POLICY = """
cover quote C Site=X Actor=under Amount=300 Tax=8000 Units=5
cover bind C Actor=buyer Ref=buy Day=2 Fault=lost
cover bind C Actor=buyer Ref=buy Day=2
cover lapse C
cover policy C
cover notify b Ref=C Key=B Actor=local
cover adjust b Actor=under Amount=400
cover adjust b Actor=agent Amount=400
cover respond b Actor=local Kind=object
cover arbitrate b Actor=panel Kind=revise
cover adjust b Actor=agent Amount=300
cover history b
cover respond b Actor=local Kind=agree
cover claim b
cover clear b
cover authorize b Actor=checker Ref=loss Fault=lost
cover authorize b Actor=checker Ref=loss
cover apply b Ref=W
treasury accept W Key=recv Actor=receive
cover apply b Ref=W
cover notify a Ref=C Key=A Actor=local
cover advance Day=3
cover lapse C
cover notify a Ref=C Key=A Actor=local
cover loss a
cover adjust a Actor=agent Amount=100
cover exposure C
cover respond a Actor=local Kind=object
cover arbitrate a Actor=panel Kind=deny
cover claim a
cover close C
cover advance Day=33
cover close C
treasury draft Z Ref=fx Amount=100 Day=2 Actor=make
treasury reserve Z Key=send Actor=pay
treasury approve Z
treasury submit Z
treasury transmit Z
treasury settle Z
treasury accept Z Key=recv Actor=receive
cover apply b Ref=Z
cover payments b
cover close C
cover statement C
"""


def continuity():
    yield "breakdown", steps(START + works(1) + works(2) + works(3) + CASCADE + POLICY)
    immediate = ""
    for event in "XYZ":
        immediate += f"""
outage report {event} Ref=F1 Kind=fire Actor=duty
outage triage {event} Actor=head Units=1
outage dispatch {event} Ref=W Key=e
outage begin {event} Ref=W
outage restore {event} Ref=W Amount=0
outage verify {event} Actor=lead Kind=pass
cover notify {event} Ref=C Key={event} Actor=boss
"""
    yield (
        "nonpayment",
        steps(
            START
            + works(1)
            + POLICY.split("cover notify b")[0]
            + immediate
            + """
cover withdraw X Actor=boss
cover adjust Y Actor=agent Amount=0
cover withdraw Y Actor=boss
cover adjust Z Actor=agent Amount=0
cover respond Z Actor=boss Kind=object
cover arbitrate Z Actor=panel Kind=uphold
cover authorize Z Actor=checker Ref=loss
cover clear Z
cover advance Day=33
cover lapse C
cover close C
cover statement C
"""
        ),
    )
