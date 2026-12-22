"""Independent lease history and dependency graph audit for scheduler."""

from collections import Counter
from graphlib import TopologicalSorter
from typing import NamedTuple

from .audit import Rejected, existing, fields, fresh, require, row


class Grant(NamedTuple):
    job: str
    worker: str
    start: int
    end: int


class Scheduler:
    actions = {
        "payment": ("merchant", "send"),
        "dock": ("merchant", "collect"),
        "label": ("merchant", "tender"),
        "payVendor": ("supply", "remit"),
        "restock": ("supply", "putaway"),
        "sale": ("sales", "export"),
        "repair": ("service", "release"),
        "produce": ("plant", "store"),
        "freight": ("fleet", "receive"),
        "receipt": ("subscription", "export"),
        "relief": ("assurance", "issue"),
        "hire": ("rental", "settle"),
    }

    def __init__(self):
        self.today = 1
        self.lanes = {}
        self.paused = set()
        self.runs = {}
        self.published = set()
        self.cancelled = set()
        self.tasks = {}
        self.graphs = {}
        self.workers = {}
        self.suspended = set()
        self.grants = {}
        self.renewals = {}
        self.endings = {}
        # Each job's initial budget and subsequent redrives have separate
        # sequences of lease IDs. Retry eligibility follows from the last one.
        self.budgets = {}
        self.reports = {}

    def job_state(self, i):
        task = self.tasks[i]
        ready, attempts = self.budgets[i][-1]
        # A second (or later) grant implies the previous one was retryable.
        # Preserve the ready day of the last attempt on success or exhaustion.
        if len(attempts) > 1:
            ready = self.endings[attempts[-2]][1] + min(30, 2 ** (len(attempts) - 2))
        if attempts:
            last = attempts[-1]
            if last not in self.endings:
                return "leased", ready, last
            reason, day = self.endings[last]
            if reason == "done":
                return "succeeded", ready, "-"
            cap = self.lanes[self.runs[task.ref].ref].amount
            if reason == "permanent" or len(attempts) >= cap:
                state = "dead"
            else:
                state = "waiting"
                ready = day + min(30, 2 ** (len(attempts) - 1))
        else:
            state = "waiting"
        return ("cancelled" if task.ref in self.cancelled else state), ready, "-"

    def run_state(self, i):
        if i in self.cancelled:
            return "cancelled"
        if i not in self.published:
            return "draft"
        if all(self.job_state(j)[0] == "succeeded" for j in self.graphs[i]):
            return "complete"
        return "active"

    def analyze(self, run, target=None):
        graph = self.graphs[run]
        order = list(TopologicalSorter(graph).static_order())
        ancestors, descendants, depths = {}, {j: set() for j in graph}, {}
        for j in order:
            parents = graph[j]
            ancestors[j] = parents.union(*(ancestors[p] for p in parents))
            depths[j] = 1 + max((depths[p] for p in parents), default=-1)
        for j in reversed(order):
            for p in graph[j]:
                descendants[p].add(j)
                descendants[p].update(descendants[j])
        if target is None:
            return {
                j: fields(
                    len(graph[j]), len(ancestors[j]), depths[j], len(descendants[j])
                )
                for j in graph
            }
        statuses = {j: self.job_state(j)[0] for j in graph}
        return {
            j: fields(
                statuses[j],
                depths[j],
                sum(statuses[p] != "succeeded" for p in graph[j]),
            )
            for j in descendants[target]
        }

    def edge(self, c):
        job = existing(self.tasks, c.id)
        parent = existing(self.tasks, c.ref)
        require(self.run_state(job.ref) == "draft", "conflict")
        require(parent.ref == job.ref, "mismatch")
        graph = self.graphs[job.ref]
        parents = graph[c.id]
        if c.op == "detach":
            require(c.ref in parents, "missing")
            parents.remove(c.ref)
            return
        fresh(parents, c.ref)
        seen, todo = set(), [c.ref]
        while todo:
            j = todo.pop()
            require(j != c.id, "cycle")
            if j not in seen:
                seen.add(j)
                todo.extend(graph[j])
        parents.add(c.ref)

    def winner(self, worker):
        w = existing(self.workers, worker)
        require(worker not in self.suspended and w.day >= self.today, "forbidden")
        require(w.ref not in self.paused, "paused")
        holders = [
            g.worker
            for i, g in self.grants.items()
            if i not in self.endings and self.workers[g.worker].ref == w.ref
        ]
        require(worker not in holders, "busy")
        require(len(holders) < self.lanes[w.ref].units, "capacity")
        candidates = []
        for r, flow in self.runs.items():
            if flow.ref != w.ref or r not in self.published or r in self.cancelled:
                continue
            for j, parents in self.graphs[r].items():
                job = self.tasks[j]
                status, ready, _ = self.job_state(j)
                if (
                    status != "waiting"
                    or ready > self.today
                    or w.kind not in ("all", job.kind)
                ):
                    continue
                if all(self.job_state(p)[0] == "succeeded" for p in parents):
                    score = job.amount + (self.today - ready) // 3
                    candidates.append((-score, ready, j))
        require(candidates, "empty")
        negative, ready, job = min(candidates)
        return job, -negative, ready

    def run(self, c, contact):
        op, i, ref, actor = c.op, c.id, c.ref, c.actor
        if op == "advance":
            require(self.today < c.day <= 365000, "stale")
            self.today = c.day
        elif op == "lane":
            fresh(self.lanes, i)
            require(1 <= c.units <= 100 and 1 <= c.day <= 30)
            require(1 <= c.amount <= 12 and 1 <= c.tax <= 1000)
            self.lanes[i] = c
        elif op in ("pause", "resume"):
            existing(self.lanes, i)
            require((i in self.paused) == (op == "resume"), "conflict")
            self.paused.symmetric_difference_update({i})
        elif op == "run":
            fresh(self.runs, i)
            existing(self.lanes, ref)
            self.runs[i] = c
            self.graphs[i] = {}
        elif op == "task":
            fresh(self.tasks, i)
            flow = existing(self.runs, ref)
            require(self.run_state(ref) == "draft", "conflict")
            require(c.kind in self.actions and 1 <= c.amount <= 100)
            require(self.today <= c.day <= 365000)
            jobs = self.graphs[ref]
            require(
                all(
                    (self.tasks[j].kind, self.tasks[j].key) != (c.kind, c.key)
                    for j in jobs
                ),
                "duplicate",
            )
            require(len(jobs) < self.lanes[flow.ref].tax, "limit")
            self.tasks[i] = c
            jobs[i] = set()
            self.budgets[i] = [(c.day, [])]
        elif op in ("depend", "detach"):
            self.edge(c)
        elif op == "impact":
            return self.analyze(existing(self.tasks, i).ref, i)
        elif op in ("plan", "publish", "cancel", "progress"):
            flow = existing(self.runs, i)
            if op == "plan":
                return self.analyze(i)
            state = self.run_state(i)
            counts = Counter(self.job_state(j)[0] for j in self.graphs[i])
            if op == "progress":
                core = flow.ref, flow.actor, state
                if c.version == 1:
                    return row(i, *core)
                return row(
                    i,
                    *core,
                    counts["waiting"],
                    counts["leased"],
                    counts["dead"],
                    counts["succeeded"],
                    counts["cancelled"],
                )
            require(
                state == "draft" or (op == "cancel" and state == "active"), "conflict"
            )
            require(actor == flow.actor, "forbidden")
            if op == "publish":
                require(self.graphs[i], "empty")
                self.published.add(i)
            else:
                require(not counts["leased"], "busy")
                self.cancelled.add(i)
        elif op == "register":
            fresh(self.workers, i)
            existing(self.lanes, ref)
            require(c.kind in self.actions or c.kind == "all")
            require(self.today <= c.day <= 365000)
            self.workers[i] = c
        elif op in ("suspend", "reinstate"):
            existing(self.workers, i)
            require((i in self.suspended) == (op == "reinstate"), "conflict")
            self.suspended.symmetric_difference_update({i})
        elif op == "next":
            return row(i, *self.winner(i))
        elif op == "claim":
            fresh(self.grants, i)
            existing(self.tasks, ref)
            winner, _, _ = self.winner(actor)
            require(ref == winner, "priority")
            worker = self.workers[actor]
            end = min(worker.day, self.today + self.lanes[worker.ref].day - 1)
            self.grants[i] = Grant(ref, actor, self.today, end)
            self.budgets[ref][-1][1].append(i)
        elif op in ("renew", "deliver", "fail", "reap", "lease"):
            return self.lease(c, contact)
        elif op in ("redrive", "job"):
            task = existing(self.tasks, i)
            status, ready, current = self.job_state(i)
            attempts = self.budgets[i][-1][1]
            if op == "job":
                key = task.key
                if task.kind == "payment" and key.startswith("P:"):
                    key = "P~" + key[2:]
                core = task.ref, task.kind, key, status
                if c.version == 1:
                    return row(i, *core)
                return row(
                    i, *core, ready, len(attempts), len(self.budgets[i]) - 1, current
                )
            require(
                status == "dead" and self.run_state(task.ref) == "active", "conflict"
            )
            require(
                actor
                not in (self.runs[task.ref].actor, self.grants[attempts[-1]].worker),
                "forbidden",
            )
            require(self.today <= c.day <= 365000)
            self.budgets[i].append((c.day, []))
        elif op == "snapshot":
            fresh(self.reports, i)
            existing(self.lanes, ref)
            self.reports[i] = self.snapshot(ref)
        elif op == "history":
            record = existing(self.reports, i)
            return row(i, *(record[:7] if c.version == 1 else record))
        else:
            raise Rejected("unknown")

    def lease(self, c, contact):
        op, i = c.op, c.id
        grant = existing(self.grants, i)
        end = self.renewals.get(i, grant.end)
        reason, day = self.endings.get(i, ("active", 0))
        if op == "lease":
            return row(
                i,
                grant.job,
                grant.worker,
                grant.start,
                end,
                int(i in self.renewals),
                reason,
                day,
            )
        if op == "deliver" and reason == "done" and c.actor == grant.worker:
            return
        require(reason == "active", "conflict")
        if op == "reap":
            require(self.today > end, "early")
            self.endings[i] = "expired", self.today
            return
        require(c.actor == grant.worker, "forbidden")
        require(self.today <= end, "expired")
        require(grant.worker not in self.suspended, "forbidden")
        if op == "renew":
            require(i not in self.renewals, "limit")
            worker = self.workers[grant.worker]
            new_end = min(worker.day, end + self.lanes[worker.ref].day)
            require(new_end > end, "horizon")
            self.renewals[i] = new_end
        elif op == "fail":
            require(c.kind in ("transient", "permanent"))
            self.endings[i] = c.kind, self.today
        else:
            task = self.tasks[grant.job]
            contact(c, *self.actions[task.kind], id=task.key)
            self.endings[i] = "done", self.today

    def snapshot(self, lane):
        ids = [i for i, g in self.grants.items() if self.workers[g.worker].ref == lane]
        ended = [i for i in ids if i in self.endings]
        reasons = Counter(self.endings[i][0] for i in ended)
        occupied = sum(self.endings[i][1] - self.grants[i].start + 1 for i in ended)
        dead = sum(
            self.job_state(j)[0] == "dead"
            for j, t in self.tasks.items()
            if self.runs[t.ref].ref == lane
        )
        return (
            lane,
            self.today,
            len(ids),
            len(ids) - len(ended),
            reasons["expired"],
            reasons["transient"] + reasons["permanent"],
            reasons["done"],
            occupied,
            dead,
        )
