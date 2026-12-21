"""Synthetic fulfillment populations. No measured agent tasks appear here."""
from itertools import product

from evaluation.scenarios import base, PATHS


def extension_cases():
    for path in PATHS:
        yield base()+[dict(Op=op, ID='a') for op in path]+[
            dict(Op=op, ID='a', Day=1, Units=10)
            for op in ('hold','schedule','amend','ship','release','release','return','cancel','advance')]
    for units, day in product((-1,0,1,9,10,12,13,10001), (-1,0,1,365000,365001)):
        yield base(stock=12)+[dict(Op='schedule', ID='a', Day=day),
            dict(Op='account',Customer='A'),dict(Op='list', SKU='X', Price=45),
            dict(Op='amend',ID='a',Units=units),dict(Op='advance',Day=1),
            dict(Op='advance',Day=365000),dict(Op='advance',Day=1), dict(Op='pay',ID='a')]
    for active, failed, retry in product((True,False),range(5),(True,False)):
        yield base()+[dict(Op='subscribe',Customer='A',Active=active),
            dict(Op='pay',ID='a'),dict(Op='ship',ID='a'),
            dict(Op='subscribe',Customer='A'),dict(Op='return',ID='a')]+[
            dict(Op='deliver',ID='a',Failed=True)]*failed+[
            dict(Op='retry' if retry else 'deliver',ID='a'),
            dict(Op='deliver',ID='a'),dict(Op='deliver',ID='a')]
    yield [dict(Op=op,ID='unknown') for op in (
        'schedule','amend','hold','release','subscribe','deliver','retry','expire')]
    yield base()+[dict(base()[-1], ID=i) for i in ['b','c','d']]+[
        dict(Op='schedule',ID=i,Day=d) for i,d in [('a',2),('c',1),('b',1),('d',1),('d',4)]]+[
        dict(Op='advance',Day=3),dict(Op='pay',ID='d'),dict(Op='hold',ID='d'),
        dict(Op='advance',Day=4),dict(Op='cancel',ID='d')]


def trading_day():
    """One interacting population with pricing, turnover, exceptions and retries."""
    for n in range(12):
        yield dict(Op='account',Customer=f'C{n}',Active=True)
        yield dict(Op='subscribe',Customer=f'C{n}',Active=n%3!=0)
    for n in range(8):
        yield dict(Op='list',SKU=f'P{n}',Price=105+n*70)
        yield dict(Op='restock',SKU=f'P{n}',Units=120)
    for n in range(48):
        key=f'order{n:02}'
        yield dict(Op='place',ID=key,Customer=f'C{n%12}',SKU=f'P{n%8}',Units=n%13+1)
        yield dict(Op='schedule',ID=key,Day=1+n%4)
        if n%4==0:
            yield dict(Op='amend',ID=key,Units=11)
        if n%5==0:
            continue
        yield dict(Op='pay',ID=key,Declined=n%11==0)
        if n%7==0:
            yield dict(Op='hold',ID=key)
            yield dict(Op='cancel',ID=key)
            continue
        yield dict(Op='ship',ID=key)
        yield dict(Op='deliver',ID=key,Failed=n%2==0)
        if n%6==0:
            yield dict(Op='return',ID=key)
    yield dict(Op='advance',Day=4)
    yield dict(Op='report')
