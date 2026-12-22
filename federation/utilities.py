"""Load settlement, fleet conversion and auction histories."""

from .incidents import START, works
from .histories import steps

METER = (
    START
    + works(1)
    + """
outage suspend F1
metering install M Ref=F1 Actor=ops Amount=100
outage reopen F1
metering install M Ref=F1 Actor=ops Amount=100
metering window late Ref=M Day=5 Units=4
metering window old Ref=M Day=1 Units=4
metering packet low Ref=M Day=1 Amount=80
metering packet high Ref=M Day=2 Amount=81
metering reading high
metering estimate gap Ref=old Day=3 Amount=70 Actor=ops
metering estimate big Ref=old Day=4 Amount=80 Actor=ops
metering gaps old
metering adjust repair Ref=low Amount=23 Actor=ops
metering cancel old
metering adjust repair Ref=low Amount=23 Actor=ops
metering trace low
metering window first Ref=M Day=1 Units=4
metering propose first Actor=ops
metering packet four Ref=M Day=4 Amount=99
metering validate four Actor=ops
metering validate four Actor=review
metering validate high Actor=review
metering propose first Actor=ops
metering period first
metering seal first Actor=ops
metering window late Ref=M Day=5 Units=4
metering seal first Actor=review
metering consumption first Version=1
metering packet delayed Ref=M Day=5 Amount=2 Tax=76 Version=2
metering upgrade M Actor=ops
metering isolate M
metering instrument M
"""
)

LEGACY = """
metering reading gap Version=1
metering reading repair
metering trace low
metering consumption first Version=1
metering consumption first
metering series first
metering instrument M
"""
DIRECTIONAL = """
metering window late Ref=M Day=5 Units=4
metering packet delayed Ref=M Day=5 Amount=2 Tax=76 Version=2
metering reconnect M
metering packet delayed Ref=M Day=5 Amount=2 Tax=76 Version=2
metering packet legacy Ref=M Day=6 Amount=6 Version=1
metering packet next Ref=M Day=7 Tax=100 Version=2
metering packet both Ref=M Day=8 Tax=80 Amount=10 Version=2
metering validate next Actor=review
metering propose late Actor=ops
metering cancel late
metering window final Ref=M Day=5 Units=4
metering propose final Actor=ops
metering seal final Actor=review
metering series final
metering consumption final
metering consumption first
metering adjust past Ref=next Actor=ops Amount=20
"""
PROCURE = """
grid invite R Site=X Day=1 Actor=proc Units=30 Amount=13
grid bid back Ref=R Actor=company Units=10 Amount=10
grid withdraw back Actor=company
grid bid a Ref=R Actor=utility Units=20 Amount=10
grid clear R Actor=trader
grid bid b Ref=R Actor=company Units=10 Amount=10
grid bid c Ref=R Actor=late Units=5 Amount=12
grid clear R Actor=utility
grid clear R Actor=trader
grid award a
grid book R
grid round R
grid confirm R Actor=buyer Ref=buy Fault=lost
grid confirm R Actor=buyer Ref=buy
grid reconcile R Actor=trader Amount=15 Tax=2
grid allocate l Ref=R Key=first Fault=lost
grid allocate l Ref=R Key=first
grid allocate p Ref=R Key=first
grid remove l
grid allocate p Ref=R Key=first
grid reconcile R Actor=trader Amount=15 Tax=2
grid balance R
grid line p
grid invoice x Ref=a Actor=utility Amount=200
grid countersign R Actor=chair
grid invoice x Ref=a Actor=utility Amount=200
grid reject x Actor=proc
grid invoice y Ref=a Actor=utility Amount=200
grid approve y Actor=trader
grid approve y Actor=chair
grid settle y Ref=W
treasury accept W Key=recv Actor=receive
grid settle y Ref=W
grid invoice z Ref=b Actor=company Amount=100
grid approve z Actor=chair
grid settle z Ref=W
grid close R
"""


def credit(w, n):
    return f"""
treasury draft {w} Ref=fx Amount={n} Day=2 Actor=make
treasury reserve {w} Key=send Actor=pay
treasury approve {w}
treasury submit {w}
treasury transmit {w}
treasury settle {w}
treasury accept {w} Key=recv Actor=receive
grid settle z Ref={w}
grid payable z
"""


REFUND = """
grid invite E Site=X Day=5 Actor=proc Units=15 Amount=10
grid bid A Ref=E Actor=power Units=9 Amount=8
grid bid B Ref=E Actor=water Units=9 Amount=8
grid bid C Ref=E Actor=city Units=2 Amount=5
grid clear E Actor=market
grid book E
grid confirm E Actor=buyer Ref=buy
grid allocate s Ref=E Key=final
grid reconcile E Actor=market Amount=10 Tax=7
grid balance E
grid invite F Site=X Day=10 Actor=proc Units=3 Amount=1
grid bid D Ref=F Actor=power Units=9 Amount=1
grid void F Actor=proc
grid award D
"""


def utilities():
    yield (
        "energy",
        steps(
            METER
            + "metering upgrade M Actor=ops\n"
            + LEGACY
            + DIRECTIONAL
            + PROCURE
            + credit("U", 37)
            + credit("V", 63)
            + """
grid evidence z
grid close R
grid report R
"""
            + REFUND
        ),
    )
    yield (
        "rounding",
        steps(
            START
            + """
grid invite P Site=X Day=12 Actor=buyer Units=999999 Amount=1000000
grid bid A Ref=P Actor=power Units=1000000 Amount=1000000
grid bid B Ref=P Actor=water Units=1000000 Amount=1000000
grid bid C Ref=P Actor=city Units=1000000 Amount=1000000
grid bid D Ref=P Actor=fuel Units=1000000 Amount=1000000
grid clear P Actor=market
grid book P
"""
        ),
    )
