"""Funded invoice controls and allocation conflict across three downstream books."""

from commerce.cases import fulfillment
from .histories import steps, POST
from .attendance import WORK, PAY
from .distribution import IMPORT


LINE = """
factor line bank Site=X Actor=pay Amount=190 Units=8000 Tax=100
factor cap limit Ref=bank Key=c Amount=120
factor application n Ref=limit Key=i Actor=orig
factor decline n Actor=pay
factor application q Ref=limit Key=i Actor=orig
factor withdraw q Actor=orig
factor freeze bank
factor application note Ref=limit Key=i Actor=orig
factor thaw bank
factor application note Ref=limit Key=i Actor=orig
factor approve note Actor=pay Ref=send Amount=200
factor revise bank Amount=1000 Units=7000 Tax=80
factor approve note Actor=pay Ref=send Amount=200
factor adjust limit Amount=500
factor approve note Actor=pay Ref=send Amount=200 Fault=lost
factor approve note Actor=pay Ref=send Amount=200
factor debtor limit
factor facility bank
factor loan note
factor fund note Ref=W
treasury accept W Key=recv Actor=receive
factor fund note Ref=W
factor loan note
factor exposure note
factor collect early Ref=note
factor age note
factor advance Day=7
factor age note
factor contest note Actor=orig
factor uphold note Actor=pay
factor portfolio bank
"""

AUDIT = """
charter grant verify Ref=X Actor=auditor Key=xa Kind=audit Amount=5 Day=5
control import W Actor=accountant
control statement W
control evidence PR Ref=W Kind=payroll Key=pay Actor=accountant
control statement W
control evidence CU Ref=W Kind=duty Key=pay Actor=accountant
control evidence FA Ref=W Kind=advance Key=note Actor=accountant
control statement W
control propose close Actor=clerk
control open exception Ref=W Actor=agent Day=1
control resolve exception Actor=agent
control escalate exception Actor=senior
control advance Day=3
control queue
control escalate exception Actor=senior
control case exception
control reject exception Ref=PR Actor=senior
control reject exception Ref=FA Actor=senior
control resolve exception Actor=senior
control proof PR
control approve W Actor=chair
control action PR Actor=clerk Ref=fixP
control action FA Actor=clerk Ref=fixL
control ticket fixP
control approve W Actor=agent
control approve W Actor=senior
control approve W Actor=chair
control propose dry Actor=clerk
control abandon dry Actor=clerk
control propose close Actor=clerk
control period
control seal close Actor=auditor Ref=verify Site=X Fault=lost
control seal close Actor=auditor Ref=verify Site=X
control register close
control history close
control period
"""


def financing():
    sales = fulfillment()
    before = sales[:133]
    assert before[-1]["Op"] == "receivable" and before[-1]["ID"] == "i"
    yield "allotment", before + steps(IMPORT + WORK + PAY + LINE + AUDIT)
    yield (
        "loss",
        before
        + steps(
            POST
            + LINE
            + """
factor contest note Actor=orig
factor writeoff note Actor=chief
factor advance Day=37
factor writeoff note Actor=chief
factor exposure note
factor portfolio bank
"""
        ),
    )
    yield (
        "priority",
        before
        + steps(POST + LINE)
        + sales[133:147]
        + steps("""
factor collect partial Ref=note
factor exposure note
factor recovery partial
factor advance Day=11
""")
        + sales[147:]
        + steps("""
factor collect finish Ref=note
factor release note
factor recovery finish
factor debtor limit
factor portfolio bank
"""),
    )
    yield (
        "recourse",
        before
        + steps(
            POST
            + LINE
            + """
treasury draft J Ref=fx Amount=230 Day=2 Actor=make
treasury reserve J Key=send Actor=pay
treasury approve J
treasury submit J
treasury transmit J
treasury settle J
treasury accept J Key=recv Actor=receive
factor recourse settlement Ref=note Key=J
factor recovery settlement
factor release note
control import J Actor=acct
control evidence R Ref=J Kind=recourse Key=settlement Actor=acct
control statement J
"""
        ),
    )
