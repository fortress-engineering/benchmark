from .histories import POST, steps

IMPORT = (
    POST
    + """
charter grant inspect Ref=X Key=xa Actor=officer Kind=inspect Amount=100 Day=4
charter grant permit Ref=X Key=xa Actor=exporter Kind=ship Amount=100 Day=4
customs importer firm Ref=X Actor=broker
customs identity firm
customs bond tiny Ref=firm Amount=100 Day=1
customs bond wide Ref=firm Amount=500 Day=2
customs manifest D Ref=firm Site=yard Kind=EU Actor=broker
customs file D Key=wide
customs goods I Ref=D SKU=fuel Amount=1000 Units=8
customs file D Key=wide
customs tariff initial SKU=fuel Kind=EU Amount=1000 Tax=500 Day=1
customs quote q SKU=fuel Kind=EU Amount=1000
customs ban EU
customs file D Key=wide
customs lift EU
customs file D Key=tiny
customs file D Key=wide
customs coverage wide
customs tariff future SKU=fuel Kind=EU Amount=2000 Tax=500 Day=2
customs advance Day=2
customs quote q SKU=fuel Kind=EU Amount=1000
customs item I
customs declaration D
customs inspect D Actor=agent Kind=hold Amount=80
customs appeal D Actor=broker
customs decide D Actor=third Amount=45
customs authorize D Key=inspect Actor=officer
customs remit pay Ref=D Key=W Amount=200 Actor=make
treasury accept W Key=recv Actor=receive
customs remit pay Ref=D Key=W Amount=200 Actor=make
customs payment pay
customs authorize D Key=inspect Actor=officer Fault=lost
customs authorize D Key=inspect Actor=officer
customs coverage wide
customs permit P Ref=I Units=8
customs consign P
customs unload P
warehouse site yard Units=15
customs unload P Fault=lost
warehouse stock Site=yard SKU=fuel
customs unload P
customs delivery P
customs finish D
customs item I
customs summary firm
"""
)

LOAD = (
    IMPORT
    + """
transit register wrong Ref=P SKU=wrong Site=yard Units=8
transit validate wrong
transit void wrong
transit register batch Ref=P SKU=fuel Site=yard Units=8
transit validate batch
transit admit batch
transit batch batch
transit license right Kind=CA SKU=fuel Units=7 Day=5
transit book load Ref=batch Key=right Units=7 Actor=sender
transit carrier van Actor=driver Amount=7
transit ground van
transit assign load Ref=van Day=2
transit restore van
transit assign load Ref=van Day=2
transit approve load Ref=permit Site=X Actor=exporter
transit advance Day=2
transit approve load Ref=permit Site=X Actor=exporter Fault=lost
transit approve load Ref=permit Site=X Actor=exporter
transit reserve load Fault=lost
warehouse reservation T~load
warehouse cancel T~load
transit reserve load
transit shipment load
transit authority right
"""
)
DISPATCH = (
    LOAD
    + """
transit depart load
warehouse restrict yard Kind=frozen
transit dispatch load
warehouse restrict yard Kind=open
transit dispatch load Fault=lost
transit dispatch load
warehouse stock Site=yard SKU=fuel
transit batch batch
transit authority right
transit advance Day=4
transit receive load Actor=rcv Units=4
transit survey load Actor=inspector Amount=10
transit recover load Units=1
transit loss load
"""
)


def border():
    yield (
        "claim",
        steps(
            DISPATCH
            + """
transit settle load Amount=21
transit settle load Amount=20
transit loss load
transit arrivals van
transit shipment load
"""
        ),
    )
    yield (
        "found",
        steps(
            DISPATCH
            + """
transit recover load Units=2
transit settle load Amount=0
transit arrivals van
"""
        ),
    )

    yield (
        "recall",
        steps(
            LOAD
            + """
transit recall load
transit release load Fault=lost
transit release load
transit book fresh Ref=batch Key=right Units=7 Actor=sender
transit assign fresh Ref=van Day=3
transit unassign fresh
transit cancel fresh
transit revoke right
transit batch batch
warehouse stock Site=yard SKU=fuel
"""
        ),
    )
    yield (
        "assessment",
        steps(
            IMPORT
            + """
customs suspend firm
customs manifest E Ref=firm Site=yard Kind=EU Actor=broker
customs license firm
customs manifest E Ref=firm Site=yard Kind=EU Actor=broker
customs goods J Ref=E SKU=fuel Units=1 Amount=3
customs remove J
customs goods K Ref=E SKU=fuel Units=1 Amount=2
customs file E Key=wide
customs withdraw E
customs manifest F Ref=firm Site=yard Kind=EU Actor=broker
customs goods L Ref=F SKU=fuel Units=1 Amount=1
customs file F Key=wide
customs inspect F Actor=s Kind=hold Amount=1
customs concede F
customs declaration F
customs summary firm
"""
        ),
    )
    yield (
        "reserve",
        steps(
            IMPORT.split("customs permit P")[0]
            + """
customs permit temp Ref=I Units=8
customs permit P Ref=I Units=5
customs retract temp
customs permit P Ref=I Units=5
customs finish D
customs delivery temp
customs item I
"""
        ),
    )
