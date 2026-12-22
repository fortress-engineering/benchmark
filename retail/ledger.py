"""Independent state projection from receipts and open obligations."""

from collections import Counter
from copy import deepcopy
from decimal import Decimal, ROUND_HALF_UP

MOVES = {
    ("reserved", "pay"): "paid",
    ("reserved", "cancel"): "cancelled",
    ("paid", "ship"): "shipped",
    ("paid", "cancel"): "cancelled",
    ("shipped", "return"): "returned",
}


class Ledger:
    def __init__(self):
        self.accounts = {}
        self.prices = {}
        self.receipts = Counter()
        self.orders = {}
        self.events = []
        self.day = 0
        self.deadlines = {}
        self.holds = {}
        self.subscriptions = {}
        self.notices = {}

    def balance(self):
        return sum(
            o["Total"]
            for o in self.orders.values()
            if o["Status"] in ("paid", "shipped")
        )

    def available(self, sku):
        return self.receipts[sku] - sum(
            o["Units"]
            for o in self.orders.values()
            if o["SKU"] == sku and o["Status"] in ("reserved", "paid", "shipped")
        )

    def observe(self, command):
        code = self._process(**command)
        products = {
            s: dict(Price=p, Stock=self.available(s)) for s, p in self.prices.items()
        }
        state = dict(
            Products=products,
            Customers=self.accounts,
            Orders=self.orders,
            History=self.events,
            Revenue=self.balance(),
        )
        extra = dict(
            Day=self.day,
            Deadlines=self.deadlines,
            Holds=self.holds,
            Subscriptions=self.subscriptions,
            Notices=self.notices,
        )
        state.update({k: v for k, v in extra.items() if v})
        return dict(Code=code, State=deepcopy(state))

    def _process(
        self,
        Op="",
        ID="",
        SKU="",
        Customer="",
        Price=0,
        Units=0,
        Active=False,
        Declined=False,
        Day=0,
        Failed=False,
    ):
        before = self.balance()
        if Op == "report":
            return "ok"
        if Op == "account":
            if not Customer:
                return "invalid"
            self.accounts[Customer] = Active
            return "ok"
        if Op == "list":
            if not SKU or not 1 <= Price <= 1_000_000:
                return "invalid"
            self.prices[SKU] = Price
            return "ok"
        if Op == "restock":
            if SKU not in self.prices:
                return "unknown_product"
            if Units <= 0 or self.receipts[SKU] + Units > 1_000_000:
                return "invalid"
            self.receipts[SKU] += Units
            return "ok"
        if Op == "advance":
            if not self.day < Day <= 365000:
                return "invalid"
            self.day = Day
            for due, key in sorted(
                (v, k) for k, v in self.deadlines.items() if v <= Day
            ):
                self.orders[key]["Status"] = "cancelled"
                del self.deadlines[key]
                self.events.append(dict(ID=key, Action="expire", Amount=0))
            return "ok"
        if Op == "subscribe":
            if Customer not in self.accounts:
                return "unknown_customer"
            if Active:
                self.subscriptions[Customer] = True
            else:
                self.subscriptions.pop(Customer, None)
            return "ok"
        if Op in ("deliver", "retry"):
            notice = self.notices.get(ID)
            if not notice:
                return "unknown_notice"
            if Op == "retry":
                if notice["Status"] != "dead":
                    return "conflict"
                notice.update(Status="pending", Attempts=0)
            else:
                if notice["Status"] != "pending":
                    return "conflict"
                notice["Attempts"] += 1
                if not Failed:
                    notice["Status"] = "delivered"
                elif notice["Attempts"] == 3:
                    notice["Status"] = "dead"
            return "ok"
        if Op in ("schedule", "amend", "hold", "release"):
            if ID not in self.orders:
                return "unknown_order"
            order = self.orders[ID]
            if Op in ("hold", "release"):
                if order["Status"] != "paid" or (ID in self.holds) == (Op == "hold"):
                    return "conflict"
                if Op == "hold":
                    self.holds[ID] = True
                else:
                    del self.holds[ID]
                return "ok"
            if order["Status"] != "reserved":
                return "conflict"
            if Op == "schedule":
                if not self.day < Day <= 365000:
                    return "invalid"
                self.deadlines[ID] = Day
                return "ok"
            if not 1 <= Units <= 10000:
                return "invalid"
            SKU = order["SKU"]
            if Units - order["Units"] > self.available(SKU):
                return "shortage"
            order.update(Units=Units, Total=self.quote(Units, SKU))
        elif Op == "place":
            if not ID or not 1 <= Units <= 10_000:
                return "invalid"
            if ID in self.orders:
                return "duplicate"
            if not self.accounts.get(Customer):
                return "inactive"
            if SKU not in self.prices:
                return "unknown_product"
            if Units > self.available(SKU):
                return "shortage"
            total = self.quote(Units, SKU)
            self.orders[ID] = dict(
                Customer=Customer,
                SKU=SKU,
                Units=Units,
                Total=int(total),
                Status="reserved",
            )
        elif Op in {action for _, action in MOVES}:
            if ID not in self.orders:
                return "unknown_order"
            target = MOVES.get((self.orders[ID]["Status"], Op))
            if target is None:
                return "conflict"
            if Op == "pay" and Declined:
                return "declined"
            if Op == "ship" and ID in self.holds:
                return "held"
            self.deadlines.pop(ID, None)
            self.holds.pop(ID, None)
            customer = self.orders[ID]["Customer"]
            if Op == "ship" and customer in self.subscriptions:
                self.notices[ID] = dict(Customer=customer, Status="pending", Attempts=0)
            self.orders[ID]["Status"] = target
        else:
            return "unknown_operation"
        self.events.append(dict(ID=ID, Action=Op, Amount=self.balance() - before))
        return "ok"

    def quote(self, units, sku):
        rate = Decimal("0.90") if units >= 10 else Decimal(1)
        return int(
            (rate * units * self.prices[sku]).quantize(
                Decimal(1), rounding=ROUND_HALF_UP
            )
        )
