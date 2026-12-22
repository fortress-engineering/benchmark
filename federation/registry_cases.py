"""Certified payload corrections and controlled release."""

from .attendance import WORK, PAY
from .histories import POST, steps
from .financing import financing

ACCOUNT = """
charter grant report Ref=X Actor=officer Key=xa Kind=report Amount=99 Day=3
charter grant auth Ref=X Actor=auditor Key=xa Kind=audit Amount=99 Day=4
filing enroll vault Ref=X Actor=officer
filing suspend vault
filing open original Ref=vault Day=1 Actor=maker
filing restore vault
filing open original Ref=vault Day=1 Actor=maker
filing submit original
filing include a Ref=original Kind=wages Key=A
filing remove a
filing include b Ref=original Kind=wages Key=A
filing item b
filing submit original
filing modernize vault
filing sender vault
filing payload original
filing sign original Ref=report Actor=officer Fault=lost
filing sign original Ref=report Actor=officer
filing send original Fault=lost
bureau inspect original
filing send original
filing poll original
bureau accept original
filing poll original
filing effective vault Day=1
filing filing original
"""

AMEND = """
filing amend first Ref=original Actor=clerk
filing include lost Ref=first Kind=wages Key=A
filing submit first
filing sign first Ref=report Actor=officer
filing send first
bureau refuse first Kind=stale
filing poll first
filing filing first
filing effective vault Day=1
filing void first
filing amend second Ref=original Actor=clerk
filing include payroll Ref=second Kind=wages Key=A
filing include duty Ref=second Kind=imports Key=D
filing include net Ref=second Kind=clearing Key=close
filing include loss Ref=second Kind=credit Key=note
factor advance Day=7
factor age note
factor contest note Actor=orig
factor advance Day=37
factor writeoff note Actor=chief
filing include loss Ref=second Kind=credit Key=note
filing submit second
filing totals second
filing payload second
filing sign second Ref=report Actor=officer
filing send second
bureau inspect second
bureau accept second
filing poll second
filing delta second
filing chain second
filing effective vault Day=1
filing payload original
"""

VAULT = """
disclosure collection legal Site=X Actor=keeper Day=4
disclosure lock legal
disclosure capture doc Ref=legal Key=original
disclosure unlock legal
disclosure capture doc Ref=legal Key=original
disclosure fetch doc
disclosure hold H Ref=doc Actor=court
disclosure restriction H
disclosure document doc
disclosure extend doc Day=6
disclosure request reject Ref=doc Actor=reader Kind=full Day=3 Units=1
disclosure reject reject Actor=keeper
disclosure request see Ref=doc Actor=reader Kind=full Day=3 Units=2
disclosure review see Actor=keeper
disclosure sign see Ref=auth Actor=auditor
disclosure view ticket Ref=see Actor=reader
disclosure read ticket Actor=reader
disclosure revoke see Actor=keeper
disclosure read ticket Actor=reader
disclosure request sum Ref=doc Actor=reader Kind=summary Day=3 Units=1
disclosure review sum Actor=keeper
disclosure sign sum Ref=auth Actor=auditor Fault=lost
disclosure sign sum Ref=auth Actor=auditor
disclosure view S Ref=sum Actor=reader
disclosure access sum
disclosure read S Actor=reader
disclosure audit doc
disclosure request expire Ref=doc Actor=reader Kind=full Day=3 Units=1
disclosure nominate doc Actor=keeper
disclosure advance Day=7
disclosure nominate doc Actor=keeper
disclosure release H Actor=court
disclosure nominate doc Actor=keeper
disclosure expire expire
disclosure nominate doc Actor=keeper
disclosure rescue doc Actor=judge
disclosure nominate doc Actor=keeper
disclosure erase doc Actor=judge
disclosure document doc
disclosure audit doc
disclosure inventory legal
"""


def records():
    yield "retention", steps(POST + WORK + PAY + ACCOUNT + VAULT)
    yield (
        "replacement",
        dict(financing())["allotment"]
        + steps(ACCOUNT + AMEND + VAULT.replace("Key=original", "Key=second")),
    )
