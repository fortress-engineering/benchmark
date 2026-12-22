"""Double-entry truth derived from immutable postings and chart ancestry."""

from .model import get, new, expect, row, Reject


class Ledger:
    def __init__(self):
        self.period = 1
        self.chart, self.grant, self.center, self.limits = {}, {}, {}, {}
        self.lines, self.weights, self.splits, self.journal = {}, {}, {}, {}
        self.books = {}

    def permitted(self, a, kind):
        return any(
            x["Ref"] == a
            and x["Kind"] == kind
            and x["Day"] >= self.period
            and not x.get("ended")
            for x in self.grant.values()
        )

    def node(self, k, group=False):
        v = get(self.chart, k)
        expect(v["group"] == group, "mismatch")
        return v

    def parts(self, k, active=True):
        return {
            i: v
            for i, v in self.lines.items()
            if v["Ref"] == k and (not active or v["state"] == "active")
        }

    def preview(self, k):
        net = {}
        for x in self.parts(k).values():
            a = x["Key"]
            net[a] = net.get(a, 0) + x["Amount"]
        return net

    def expense(self, k):
        return sum(
            n for i, n in self.preview(k).items() if self.chart[i]["kind"] == "expense"
        )

    def spend(self, k):
        return sum(
            self.expense(i)
            for i, x in self.journal.items()
            if x["state"] == "posted"
            and x["period"] == self.period
            and x["center"] == k
        )

    def trial(self, k):
        before = debit = credit = 0
        for x in self.lines.values():
            j = self.journal[x["Ref"]]
            if (
                j["state"] != "posted"
                or x["state"] != "active"
                or k not in self.chart[x["Key"]]["chain"]
            ):
                continue
            n = x["Amount"]
            if j["period"] < self.period:
                before += n
            elif n > 0:
                debit += n
            else:
                credit -= n
        return (
            get(self.chart, k)["kind"],
            before,
            debit,
            credit,
            before + debit - credit,
        )

    def execute(self, c, call):
        op, k, r, key, a, kind = [
            c.get(f, "") for f in "Op ID Ref Key Actor Kind".split()
        ]
        u, n, day = [c.get(f, 0) for f in "Units Amount Day".split()]

        def current():
            expect(day == self.period, "stale")

        def permission(name):
            expect(self.permitted(a, name), "forbidden")

        def state(i, name):
            j = get(self.journal, i)
            expect(j["state"] == name)
            return j

        def create(center, reason="ordinary", original="-"):
            self.journal[k] = dict(
                center=center,
                reason=reason,
                original=original,
                state="draft",
                actor=a,
                period=self.period,
            )

        def add(i, j, acct, amount):
            self.lines[i] = dict(Ref=j, Key=acct, Amount=amount, state="active")

        if op == "group":
            new(self.chart, k)
            expect(kind in ("asset", "expense", "equity", "debt", "income"), "invalid")
            chain = [k]
            if r:
                p = self.node(r, True)
                expect(p["kind"] == kind, "mismatch")
                chain += p["chain"]
            expect(len(chain) <= 6, "limit")
            self.chart[k] = dict(kind=kind, chain=chain, group=True)
        elif op == "account":
            new(self.chart, k)
            p = self.node(r, True)
            self.chart[k] = dict(
                kind=p["kind"], chain=[k] + p["chain"], group=False, frozen=False
            )
        elif op in ("freeze", "restore"):
            t = self.node(k)
            expect(t["frozen"] != (op == "freeze"))
            t["frozen"] = not t["frozen"]
        elif op == "center":
            new(self.center, k)
            self.center[k] = a
        elif op == "grant":
            new(self.grant, k)
            expect(
                kind in ("prepare", "approve", "audit") and day >= self.period,
                "invalid",
            )
            self.grant[k] = dict(c)
        elif op == "revoke":
            t = get(self.grant, k)
            expect(not t.get("ended"))
            t["ended"] = True
        elif op == "budget":
            manager = get(self.center, k)
            current()
            expect(manager == a, "forbidden")
            expect(0 < n <= 10**12, "invalid")
            expect(n >= self.spend(k), "exposure")
            self.limits[k] = n
        elif op == "allowance":
            v = get(self.center, k)
            limit = self.limits.get(k, 0)
            used = self.spend(k)
            return row(k, self.period, v, limit, used, limit - used)
        elif op == "journal":
            new(self.journal, k)
            get(self.center, r)
            current()
            permission("prepare")
            create(r)
        elif op == "line":
            new(self.lines, k)
            state(r, "draft")
            self.node(key)
            expect(0 < abs(n) <= 10**12, "invalid")
            expect(len(self.parts(r, False)) < 32, "limit")
            add(k, r, key, n)
        elif op == "redact":
            x = get(self.lines, k)
            state(x["Ref"], "draft")
            expect(x["state"] == "active")
            x["state"] = "removed"
        elif op == "weights":
            new(self.weights, k)
            self.node(key)
            ws = [v["Key"] for v in self.weights.values() if v["Ref"] == r]
            expect(key not in ws, "duplicate")
            expect(1 <= u <= 10000, "invalid")
            expect(len(ws) < 16, "limit")
            self.weights[k] = c
        elif op == "distribute":
            new(self.splits, k)
            state(r, "draft")
            ws = {
                v["Key"]: v["Units"] for v in self.weights.values() if v["Ref"] == key
            }
            expect(ws, "missing")
            expect(len(ws) >= 2 and 0 < abs(n) <= 10**12, "invalid")
            scale = sum(ws.values())
            quotas = {i: divmod(abs(n) * v, scale) for i, v in ws.items()}
            extra = abs(n) - sum(q[0] for q in quotas.values())
            winners = sorted(quotas, key=lambda i: (-quotas[i][1], i))[:extra]
            shares = {
                i: (q[0] + int(i in winners)) * (1 if n > 0 else -1)
                for i, q in quotas.items()
            }
            expect(all(shares.values()), "dust")
            expect(len(self.parts(r, False)) + len(ws) <= 32, "limit")
            for i, v in shares.items():
                add(f"D~{k}~{i}", r, i, v)
            self.splits[k] = {i: str(v) for i, v in shares.items()}
        elif op == "split":
            return get(self.splits, k)
        elif op == "detail":
            x = get(self.lines, k)
            return row(k, x["Ref"], x["Key"], x["Amount"], x["state"])
        elif op == "preview":
            get(self.journal, k)
            return {i: str(v) for i, v in self.preview(k).items()}
        elif op == "void":
            j = get(self.journal, k)
            expect(j["state"] in ("draft", "submitted"))
            expect(j["actor"] == a, "forbidden")
            j["state"] = "void"
        elif op == "submit":
            j = state(k, "draft")
            permission("prepare")
            expect(j["actor"] == a, "forbidden")
            vs = self.preview(k).values()
            expect(sum(vs) == 0, "unbalanced")
            expect(sum(bool(x) for x in vs) >= 2, "empty")
            j["state"] = "submitted"
        elif op == "attach":
            j = state(k, "submitted")
            expect(j["reason"] == "ordinary" and "source" not in j)
            routes = dict(
                build=("plant", "entry"),
                sale=("sales", "receivable"),
                service=("service", "invoice"),
                payout=("merchant", "payment"),
                refund=("merchant", "payment"),
            )
            expect(kind in routes, "invalid")
            svc, read = routes[kind]
            expect(
                not any(
                    z["state"] != "void" and z.get("bind") == (svc, r)
                    for z in self.journal.values()
                ),
                "duplicate",
            )
            values = call(c, svc, read, ID=r)[r].split(":")
            if svc == "merchant":
                expect(values[0] == kind, "mismatch")
                expect(values[4] in ("settled", "reversed"), "waiting")
                amount = int(values[2])
            elif svc == "plant":
                amount = sum(map(int, values[-2:]))
            elif svc == "sales":
                amount = int(values[3])
            else:
                amount = int(values[0])
            expect(
                amount == sum(x for x in self.preview(k).values() if x > 0), "mismatch"
            )
            j.update(source=(kind, r.replace("P:", "P~"), amount), bind=(svc, r))
        elif op == "source":
            return row(k, *get(self.journal, k).get("source", ("-", "-", 0)))
        elif op == "approve":
            j = state(k, "submitted")
            permission("approve")
            center = j["center"]
            expect(a not in (j["actor"], self.center[center]), "forbidden")
            expect(all(not self.chart[i]["frozen"] for i in self.preview(k)), "frozen")
            expect(
                self.spend(center) + self.expense(k) <= self.limits.get(center, 0),
                "budget",
            )
            j.update(state="posted", approver=a)
        elif op == "status":
            j = get(self.journal, k)
            rest = () if c.get("Version") == 1 else (j["reason"], j["original"])
            return row(
                k,
                j["center"],
                j["period"],
                j["actor"],
                j["state"],
                j.get("approver", "-"),
                *rest,
            )
        elif op == "trial":
            return row(k, *self.trial(k))
        elif op == "close":
            current()
            permission("audit")
            expect(
                all(
                    j["state"] not in ("draft", "submitted")
                    for j in self.journal.values()
                ),
                "pending",
            )
            posted = [
                j
                for j in self.journal.values()
                if j["state"] == "posted" and j["period"] == self.period
            ]
            expect(
                all(a not in (j["actor"], j["approver"]) for j in posted), "forbidden"
            )
            trial = {i: self.trial(i) for i in self.chart}

            def total(kind):
                return sum(
                    line[2] - line[3]
                    for i, line in trial.items()
                    if line[0] == kind and not self.chart[i]["group"]
                )

            rev, exp = -total("income"), total("expense")
            self.books[day] = (trial, (rev, exp, rev - exp, a, len(posted)))
            self.limits.clear()
            self.period += 1
        elif op == "historical":
            values = get(get(self.books, day)[0], k)
            return row(k, *(values[:-1] if c.get("Version") == 1 else values))
        elif op == "income":
            return row(day, *get(self.books, day)[1])
        elif op in ("correction", "reverse"):
            new(self.journal, k)
            j = state(r, "posted")
            expect(j["reason"] == "ordinary")
            expect(self.period > j["period"], "open")
            reverse = op == "reverse"
            if reverse:
                expect(
                    all(
                        x["reason"] != "reversal"
                        or x["original"] != r
                        or x["state"] == "void"
                        for x in self.journal.values()
                    ),
                    "duplicate",
                )
            permission("prepare")
            expect(a != j["approver"], "forbidden")
            create(j["center"], "reversal" if reverse else "correction", r)
            if reverse:
                for idx, (_, v) in enumerate(sorted(self.parts(r).items()), 1):
                    add(f"V~{k}~{idx}", k, v["Key"], -v["Amount"])
                self.journal[k]["state"] = "submitted"
        elif op == "chain":
            expect(get(self.journal, k)["reason"] == "ordinary")
            return {
                i: row(i, j["reason"], j["period"], j["approver"])[i]
                for i, j in self.journal.items()
                if j["original"] == k and j["state"] == "posted"
            }
        else:
            raise Reject("unknown")
