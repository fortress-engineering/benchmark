"""Delivery, commissioning and reassessment, including late independent effects."""

from commerce.factory import manufacture
from .histories import steps, POST, ORGANIZATION
from .attendance import WORK

RIGHTS = """
charter grant buy Ref=X Actor=buyer Key=xa Kind=procure Amount=30000 Day=8
"""
SETUP = """
project charter P Site=X Actor=pm Amount=900 Day=10 Fault=offline
project charter P Site=X Actor=pm Amount=900 Day=10
project freeze P Day=1
project task prep Ref=P Kind=labor Units=2 Amount=190
project task ship Ref=P Kind=external Units=3 Amount=210
project task sign Ref=P Kind=labor Units=1 Amount=100
project task test Ref=P Kind=materials Units=3 Amount=200
project precede ship Ref=prep
project precede test Ref=prep
project precede sign Ref=test
project precede sign Ref=ship
project precede prep Ref=sign
project precede prep Ref=prep
project precede ship Ref=prep
project precede test Ref=ship
project plan P Day=4
project freeze P Day=4
project detach test Ref=ship
project plan P Day=4
project project P
project freeze P Day=1
project baseline P
project release P Actor=buyer Ref=buy Fault=lost
charter receipt P Key=project
project release P Actor=buyer Ref=buy
project start prep Actor=lead
project change big Ref=prep Actor=pm Amount=201
project decide big Actor=chief Kind=accept
project change rev Ref=prep Actor=pm Amount=11
project variation rev
project decide rev Actor=pm Kind=accept
project decide rev Actor=chief Kind=accept
project decide big Actor=chief Kind=accept
project project P
project activity prep
"""
EARN = """
project post a Ref=prep Key=S Fault=offline
project post a Ref=prep Key=S
project cost a
project update prep Units=62 Actor=lead
project update prep Units=62 Actor=lead
project report P
project update prep Units=100 Actor=lead
project check prep Actor=qc Kind=rework
project advance Day=3
project start ship Actor=clerk
project report P
project update prep Units=100 Actor=lead
project check prep Actor=lead Kind=pass
project check prep Actor=qc Kind=pass
project start ship Actor=clerk
project advance Day=5
project start ship Actor=clerk
project post b Ref=ship Key=W
treasury accept W Key=recv Actor=receive
project post b Ref=ship Key=W
project post again Ref=ship Key=W
project cost b
project update ship Actor=clerk Units=100
project check ship Actor=qc Kind=pass
project start test Actor=lead
project update test Actor=lead Units=100
project check test Actor=qc Kind=pass
project close P
project advance Day=14
project start sign Actor=inspector
project update sign Actor=inspector Units=100
project check sign Actor=qc Kind=pass
project close P
project decide big Actor=chief Kind=deny
project variation big
project close P
project report P
project advance Day=20
project certificate P Version=1
project archive P
project report P
project certificate P
"""
FIXED = """
assets acquire A Ref=P Actor=pm
assets acquire A Ref=P Actor=owner Fault=lost
assets acquire A Ref=P Actor=owner
assets acquire B Ref=P Actor=owner
assets component scrap Ref=A Amount=20 Units=1
assets part scrap
assets remove scrap
assets component shell Ref=A Amount=301 Tax=10 Units=7
assets activate A Actor=buyer Key=buy
assets component cover Ref=A Amount=103 Tax=1 Units=1
assets component cover Ref=A Amount=102 Tax=1 Units=1
assets activate A Actor=buyer Key=buy Fault=lost
charter audit buy
assets activate A Actor=buyer Key=buy
assets register A
assets schedule shell
assets close first
assets charge cover
assets dispose cover Actor=cash Amount=20
assets part cover
assets undo cover Actor=owner
assets detail cover Day=1
assets charge cover
assets charge shell
assets assess cut Ref=shell Actor=owner Amount=200 Units=3
assets close first
assets statement first
assets detail shell Day=1
assets detail shell Day=0
assets detail shell Day=1200
assets detail shell Day=1201
assets detail missing Day=1201
assets current
assets assess old Ref=shell Actor=owner Amount=1 Units=1
assets assess old Ref=shell Actor=owner Amount=20 Units=1
assets charge shell
assets decide old Actor=audit Kind=reject
assets assessment old
assets assess cut Ref=shell Actor=owner Amount=200 Units=3
assets close second
assets decide cut Actor=owner Kind=approve
assets decide cut Actor=audit Kind=approve
assets assessment cut
assets schedule shell
assets dispose cover Actor=cash Amount=20
assets sale cover
assets charge shell
assets part shell Version=1
assets close second
assets statement second
assets part shell
assets schedule shell
assets dispose shell Actor=cash Amount=100
assets sale shell
assets register A
assets close third
assets statement third
"""


def delivery():
    yield "improvements", steps(POST + WORK + RIGHTS + SETUP + EARN + FIXED)
    yield (
        "capitalization",
        manufacture()
        + steps(
            ORGANIZATION
            + RIGHTS
            + """
charter cap X Amount=50000
project charter P Site=X Actor=pm Amount=25000 Day=365000
project task A Ref=P Kind=materials Units=1 Amount=25000
project plan P Day=365000
project freeze P Day=1
project release P Actor=buyer Ref=buy
project start A Actor=worker
project post order Ref=A Key=j Fault=lost
project post order Ref=A Key=j
project cost order
project report P
"""
        ),
    )
    yield (
        "constraints",
        steps(
            ORGANIZATION
            + """
project charter P Site=X Actor=pm Amount=500 Day=2
project charter Q Site=X Actor=pm Amount=500 Day=2
project task A Ref=P Kind=materials Units=3 Amount=500
project task B Ref=Q Kind=materials Units=1 Amount=501
project precede A Ref=B
project plan P Day=2
project freeze P Day=1
project freeze Q Day=1
project advance Day=365000
project advance Day=365001
"""
        ),
    )
