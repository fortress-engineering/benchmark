from .histories import POST, ORGANIZATION, steps

CONTROL = """
charter grant rec Ref=X Actor=controller Key=xa Kind=report Amount=10000 Day=4
charter grant attest Ref=X Actor=chief Key=xa Kind=audit Amount=500 Day=4
recognition book bx Ref=X Actor=controller
recognition book by Ref=Y Actor=other
recognition owner bx
recognition lock bx
recognition acquire R Ref=bx Key=W Kind=transfer Actor=clerk
recognition unlock bx
"""
CONTRACT = (
    POST
    + CONTROL
    + """
recognition acquire R Ref=bx Key=W Kind=transfer Actor=clerk
treasury accept W Key=recv Actor=receive
recognition acquire R Ref=bx Key=W Kind=transfer Actor=clerk Fault=lost
recognition acquire R Ref=bx Key=W Kind=transfer Actor=clerk
recognition origin R
recognition submit R
recognition split removed Ref=R Amount=5 Day=1 Units=1 Kind=point
recognition remove removed
recognition split a Ref=R Amount=5 Day=1 Units=3 Kind=straight
recognition split b Ref=R Amount=6 Day=1 Units=2 Kind=point
recognition submit R
recognition return R
recognition submit R
recognition line a
recognition authorize R Key=rec Actor=controller Fault=lost
recognition return R
recognition authorize R Key=rec Actor=controller
recognition advance Day=4
recognition deliver b Day=2
recognition line b Version=1
recognition line b
recognition cut c Day=2
recognition calculate E Ref=c Key=a
recognition seal c
recognition movement E
recognition calendar
recognition revision R
recognition migrate
recognition calculate F Ref=c Key=b
recognition period c
recognition seal c
recognition movement F
recognition position R
recognition roll c
"""
)

CREDIT = """
recognition propose Q Ref=R Actor=clerk Amount=100
recognition propose Z Ref=R Actor=clerk Amount=90
recognition apply Q Actor=controller
recognition apply Z Actor=controller
recognition reject Z Actor=controller
recognition offer Q
recognition revision R
recognition position R
recognition cut d Day=3
recognition calculate G Ref=d Key=a
recognition calculate H Ref=d Key=b
recognition seal d
recognition movement G
recognition movement H
recognition position R
recognition roll c
recognition roll d
"""

PACK = """
consolidation group G Actor=chief Kind=USD
consolidation member M Ref=G Key=bx Amount=10000
consolidation member N Ref=G Key=by Amount=6000
consolidation open P Ref=G Key=c Actor=prep
consolidation exclude N
consolidation stake M Amount=5000
consolidation rate P Ref=M Amount=10000
consolidation gather P
consolidation rate P Ref=N Amount=12345
consolidation perimeter P
consolidation gather P
consolidation imports P
consolidation classify P Ref=E
consolidation classify P Ref=F
consolidation match P Ref=E Key=N Amount=60 Actor=clerk
consolidation contest P Ref=E
consolidation match P Ref=F Key=N Amount=109 Actor=clerk
consolidation submit P
consolidation resolve P Ref=E Actor=chief
consolidation pair P Ref=E
consolidation submit P
consolidation report P
consolidation certify P Ref=attest Actor=chief Fault=lost
consolidation certify P Ref=attest Actor=chief
consolidation release P Day=5
consolidation pack P
consolidation archive G
"""

NEXT = """
consolidation reinstate N
consolidation affiliation M
consolidation open U Ref=G Key=d Actor=prep
consolidation void U
consolidation open S Ref=G Key=d Actor=prep
consolidation rate S Ref=M Amount=10000
consolidation rate S Ref=N Amount=10000
consolidation gather S
consolidation imports S
consolidation classify S Ref=G
consolidation classify S Ref=H
consolidation match S Ref=G Key=N Amount=-15 Actor=clerk
consolidation match S Ref=H Key=N Amount=-54 Actor=clerk
consolidation submit S
consolidation report S
consolidation certify S Ref=attest Actor=chief
consolidation release S Day=5
consolidation release S Day=6
consolidation variance S Ref=P
consolidation pack S Version=1
consolidation archive G
"""


def reporting():
    from commerce.metering import metering
    from commerce.cases import fulfillment

    yield "restatement", steps(CONTRACT + PACK + CREDIT + NEXT)
    yield (
        "abandon",
        steps(
            CONTRACT
            + """
recognition cut archived Day=3
recognition calculate excess Ref=archived Key=b
recognition abandon archived
recognition movement excess
recognition calendar
"""
        ),
    )
    for kind, seq in (("trade", fulfillment()), ("term", metering())):
        yield (
            "recognize-" + kind,
            seq
            + steps(
                ORGANIZATION
                + CONTROL
                + f"""
recognition acquire R Ref=bx Key=i Kind={kind} Actor=clerk
recognition origin R
recognition cancel R Actor=clerk
recognition acquire accepted Ref=bx Key=i Kind={kind} Actor=clerk
recognition origin accepted
"""
            ),
        )
