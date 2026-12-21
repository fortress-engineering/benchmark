"""Independent state projection from receipts and open obligations."""
from collections import Counter
from copy import deepcopy
from decimal import Decimal, ROUND_HALF_UP

MOVES = {
    ("reserved", "pay"): "paid", ("reserved", "cancel"): "cancelled",
    ("paid", "ship"): "shipped", ("paid", "cancel"): "cancelled",
    ("shipped", "return"): "returned",
}


class Ledger:
    def __init__(self):
        self.accounts = {}
        self.prices = {}
        self.receipts = Counter()
        self.orders = {}
        self.events = []

    def balance(self):
        return sum(o['Total'] for o in self.orders.values() if o['Status'] in ('paid', 'shipped'))

    def available(self, sku):
        return self.receipts[sku] - sum(
            o['Units'] for o in self.orders.values()
            if o['SKU'] == sku and o['Status'] in ('reserved', 'paid', 'shipped'))

    def observe(self, command):
        code = self._process(**command)
        products = {s: dict(Price=p, Stock=self.available(s)) for s, p in self.prices.items()}
        state = dict(Products=products, Customers=self.accounts, Orders=self.orders,
                     History=self.events, Revenue=self.balance())
        return dict(Code=code, State=deepcopy(state))

    def _process(self, Op='', ID='', SKU='', Customer='', Price=0, Units=0,
                 Active=False, Declined=False):
        before = self.balance()
        if Op == 'report':
            return 'ok'
        if Op == 'account':
            if not Customer:
                return 'invalid'
            self.accounts[Customer] = Active
            return 'ok'
        if Op == 'list':
            if not SKU or not 1 <= Price <= 1_000_000:
                return 'invalid'
            self.prices[SKU] = Price
            return 'ok'
        if Op == 'restock':
            if SKU not in self.prices:
                return 'unknown_product'
            if Units <= 0 or self.receipts[SKU] + Units > 1_000_000:
                return 'invalid'
            self.receipts[SKU] += Units
            return 'ok'
        if Op == 'place':
            if not ID or not 1 <= Units <= 10_000:
                return 'invalid'
            if ID in self.orders:
                return 'duplicate'
            if not self.accounts.get(Customer):
                return 'inactive'
            if SKU not in self.prices:
                return 'unknown_product'
            if Units > self.available(SKU):
                return 'shortage'
            rate = Decimal('0.90') if Units >= 10 else Decimal(1)
            total = (rate * Units * self.prices[SKU]).quantize(Decimal(1), rounding=ROUND_HALF_UP)
            self.orders[ID] = dict(Customer=Customer, SKU=SKU, Units=Units,
                                   Total=int(total), Status='reserved')
        elif Op in {action for _, action in MOVES}:
            if ID not in self.orders:
                return 'unknown_order'
            target = MOVES.get((self.orders[ID]['Status'], Op))
            if target is None:
                return 'conflict'
            if Op == 'pay' and Declined:
                return 'declined'
            self.orders[ID]['Status'] = target
        else:
            return 'unknown_operation'
        self.events.append(dict(ID=ID, Action=Op, Amount=self.balance() - before))
        return 'ok'
