"""Public conformance population, independent of the hidden research tasks."""
from itertools import product
from random import Random

ACTIONS = ('pay', 'ship', 'cancel', 'return')
PATHS = ((), ('pay',), ('cancel',), ('pay', 'cancel'), ('pay', 'ship'),
         ('pay', 'ship', 'return'))


def base(price=105, stock=100, units=11):
    return [dict(Op='account', Customer='A', Active=True),
            dict(Op='list', SKU='X', Price=price),
            dict(Op='restock', SKU='X', Units=stock),
            dict(Op='place', SKU='X', ID='a', Customer='A', Units=units)]


def cases():
    for path, action, declined in product(PATHS, ACTIONS, (False, True)):
        yield base() + [dict(Op=op, ID='a') for op in path] + [
            dict(Op=action, ID='a', Declined=declined), dict(Op='report')]
    for price, units, stock in product((0, 1, 5, 1_000_000, 1_000_001),
                                       (-1, 0, 1, 9, 10, 11, 10_000, 10_001),
                                       (0, 9, 1_000_000, 1_000_001)):
        yield base(price, stock, units) + [
            dict(Op='restock', SKU='X', Units=1), dict(Op='pay', ID='a'),
            dict(Op='cancel', ID='a'), dict(Op='report')]
    yield [dict(Op='account'), dict(Op='list', Price=9), {}, dict(Op='unknown')]
    yield base() + [dict(Op='account', Customer='A'), dict(Op='list', SKU='X', Price=1),
                    dict(Op='pay', ID='a'), dict(Op='ship', ID='a'),
                    dict(Op='return', ID='a'), base()[-1], dict(base()[-1], ID='b')]
    for seed in range(10):
        rng = Random(seed)
        commands = base()
        for _ in range(60):
            commands.append(dict(
                Op=rng.choice(('place', 'place', 'place', 'account', 'restock', 'list', *ACTIONS)),
                SKU=rng.choice('XY'), ID=rng.choice('abcd'), Customer=rng.choice('AB'),
                Units=rng.randint(1, 15), Active=rng.choice([True, False]),
                Price=rng.randint(1, 150), Declined=rng.choice([True, False])))
        yield commands
