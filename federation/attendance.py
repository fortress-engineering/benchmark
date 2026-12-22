from .histories import steps, POST, ORGANIZATION

WORK = """
charter grant employ Ref=X Actor=boss Key=xa Kind=employ Amount=100 Day=4
roster office plant Ref=X Actor=boss Amount=1
roster person W Ref=plant Actor=worker Amount=50 Units=4
roster shift S Ref=plant Kind=load Day=2 Units=4
roster offer S Ref=W
roster publish S Actor=boss
roster skill Cert Ref=W Kind=load Day=10
roster publish S Actor=boss
roster duty S
roster revise W Amount=111 Units=2
roster worker W
roster load plant Day=3
roster enter S Actor=worker
roster advance Day=2
roster enter S Actor=worker
roster exit S Actor=worker
roster advance Day=6
roster exit S Actor=worker
roster amend S Actor=worker Day=2 Units=4
roster time S
roster approve S Ref=employ Actor=boss Fault=lost
roster approve S Ref=employ Actor=boss
roster record S
roster week W Day=1
"""
PAY = """
payroll enroll worker Ref=W Tax=0 Amount=0
payroll run A Ref=A Day=1 Actor=prep
payroll verify A Ref=worker
payroll import a Ref=A Key=S
payroll drop a
payroll import i Ref=A Key=S
payroll source i
payroll verify A Ref=worker
payroll block worker
payroll calculate A
payroll unblock worker
payroll change worker Tax=1000 Amount=100
payroll profile worker
payroll calculate A
payroll slip A Ref=worker
payroll reopen A
payroll change worker Tax=0 Amount=100
payroll calculate A
payroll submit A
payroll authorize A Site=X Ref=send Actor=pay
payroll slip A Ref=worker
payroll release reserve Ref=A Key=worker Amount=20
payroll release pay Ref=A Key=worker Amount=200
payroll cancel reserve
payroll release pay Ref=A Key=worker Amount=200
payroll payment pay
payroll liability A
payroll close A
payroll confirm pay Ref=W
treasury accept W Key=recv Actor=receive
payroll confirm pay Ref=W
payroll close A
payroll summary A
payroll liability A
"""


def work():
    yield (
        "closing-hour",
        steps(
            ORGANIZATION
            + WORK
            + """
roster skill tail Ref=W Kind=load Day=41667
roster shift end Ref=plant Kind=load Day=1000000 Units=1
roster offer end Ref=W
roster publish end Actor=boss
roster advance Day=1000000
roster enter end Actor=worker
roster exit end Actor=worker
roster advance Day=1000001
roster exit end Actor=worker
roster approve end Ref=employ Actor=boss
roster record end
roster week W Day=5953
"""
        ),
    )
    yield "wages", steps(POST + WORK + PAY)
    yield (
        "availability",
        steps(
            ORGANIZATION
            + WORK
            + """
roster shift V Ref=plant Kind=load Day=26 Units=4
roster request L Ref=W Day=25 Units=10
roster decide L Actor=boss Kind=grant
roster offer V Ref=W
roster publish V Actor=boss
roster absence L
roster withdraw L
roster publish V Actor=boss
roster person Q Ref=plant Actor=sam Amount=20 Units=1
roster skill id Ref=Q Kind=load Day=4
roster shift T Ref=plant Kind=load Day=26 Units=4
roster offer T Ref=Q
roster publish T Actor=boss
roster limit plant Amount=2
roster publish T Actor=boss
roster limit plant Amount=1
roster cancel T
roster limit plant Amount=1
roster invalidate Cert
roster credential Cert
roster suspend W
roster advance Day=26
roster enter V Actor=worker
roster restore W
roster enter V Actor=worker
roster advance Day=30
roster miss V
roster duty V
roster shift P Ref=plant Kind=load Day=50 Units=6
roster offer P Ref=W
roster retract P
roster request L2 Ref=W Day=50 Units=6
roster decide L2 Actor=boss Kind=refuse
payroll run week Ref=A Day=1 Actor=boss
payroll void week
"""
        ),
    )

    yield (
        "boundary",
        steps(
            ORGANIZATION
            + WORK
            + """
roster holiday plant Day=7
roster shift N Ref=plant Kind=load Day=165 Units=8
roster offer N Ref=W
roster publish N Actor=boss
roster holiday plant Day=8
roster advance Day=165
roster enter N Actor=worker
roster advance Day=173
roster exit N Actor=worker
roster approve N Ref=employ Actor=boss
roster record N
roster time N
roster week W Day=1
roster week W Day=2
payroll enroll worker Ref=W Tax=1000 Amount=0
payroll run first Ref=A Day=1 Actor=c
payroll run next Ref=A Day=2 Actor=c
payroll import a Ref=first Key=N
payroll import b Ref=next Key=N
payroll import c Ref=first Key=S
payroll calculate next
payroll calculate first
payroll slip next Ref=worker
payroll slip first Ref=worker
"""
        ),
    )
