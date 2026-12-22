"""Forward transition model. No implementation imports or calls to the audit oracle."""
from copy import deepcopy


def evaluate(commands):
    orders, paid, credits, closed = {}, {}, {}, {}
    period, net = 1, 0
    rows = []

    def decide(c):
        nonlocal period, net
        op = c.get("Op")
        name, key = c.get("ID", ""), c.get("Key", "")
        qty, total = c.get("Units", 0), c.get("Total", 0)
        if op == "import":
            if not name or not 1 <= qty <= 10000 or not 1 <= total <= 10**10:
                return "invalid"
            if name in orders:
                return "duplicate"
            orders[name] = (qty, total, 0)
        elif op == "grant":
            if not name or not key or not 1 <= qty <= 10000:
                return "invalid"
            if key in credits:
                x = credits[key]
                return "ok" if (x["ID"], x["Units"]) == (name, qty) else "conflict"
            if name not in orders:
                return "missing"
            limit, gross, used = orders[name]
            if used + qty > limit:
                return "shortage"
            amount = gross * (used + qty) // limit - gross * used // limit
            if amount == 0:
                return "dust"
            orders[name] = (limit, gross, used + qty)
            credits[key] = dict(ID=name, Status="pending", Units=qty, Amount=amount,
                                Posted=0, Reversed=0)
        elif op in ("send", "reconcile", "reverse"):
            if key not in credits:
                return "missing"
            x = credits[key]
            if op == "reverse":
                if x["Status"] != "settled":
                    return "conflict"
                x.update(Status="reversed", Reversed=period)
                net -= x["Amount"]
            elif x["Status"] == "pending":
                fault = c.get("Fault")
                if op == "send" and fault not in ("offline", "mismatch"):
                    paid[key] = x["Amount"]
                reply = fault or ("confirmed" if key in paid else "absent")
                calls.append((op, key, x["Amount"], reply))
                if reply != "confirmed":
                    return {"offline":"deferred", "lost":"deferred",
                            "mismatch":"disputed", "absent":"unmatched"}[reply]
                x.update(Status="settled", Posted=period)
                net += x["Amount"]
        elif op == "close":
            closed[str(period)] = net
            period += 1
        elif op != "report":
            return "unknown"
        return "ok"

    for c in commands:
        calls = []
        code = decide(c)
        old = c.get("Version") == 1
        rows.append((dict(Code=code, Period=period, Net=net,
                          Remaining={k:u-g for k,(u,_,g) in orders.items()},
                          Credits=None if old else deepcopy(credits),
                          Closed=None if old else closed.copy()), next(iter(calls), None)))
    return rows
