"""Deterministic reference exports and an independent finite scenario oracle.

Synthetic development projects only. Candidate processes receive commands, never truth.
"""

import json
import secrets
from edition2.checkpoints import require, CAP
from edition2.inference import blocks

PROFILES = ("conventional_go", "clean", "hexagonal", "domain_driven")
SIZES = {"clinic": 3, "grid": 9}
PROGRAMS = {
    "locate": (
        "comprehension",
        "Before editing, name the quota owner, dependent, policy contract and test file.",
    ),
    "practice": (
        "comprehension",
        "Trace a valid operation and one refusal. Locate the responsible rule.",
    ),
    "feature": (
        "development",
        "Add a priority selector increasing daily capacity by two only on priority requests. Preserve all old replies and test both cases.",
    ),
    "replace": (
        "modification",
        "Replace the policy provider with two interchangeable implementations. Keep callers and historical bytes intact.",
    ),
    "repair": (
        "diagnostics",
        "Find the first bad transformation at exact capacity. Supply a witness, explain propagation, fix it and add a regression test.",
    ),
    "predict": (
        "comprehension",
        "Predict affected sites and the result before changing shared capacity. Name the first edit and tests.",
    ),
    "review": (
        "comprehension",
        "Review the supplied patch. Locate each defect with a replayable input or report none.",
    ),
    "policy": (
        "development",
        "After priority support, disallow priority for channel zero. Preserve existing nonpriority histories.",
    ),
    "handoff": (
        "development",
        "Take over this branch. Add an audit query reporting total used capacity without writing an event.",
    ),
    "rollback": (
        "modification",
        "Recover the prior release from its journal. Continue, retry, roll back and verify historical replies.",
    ),
    "adoption": (
        "modification",
        "Migrate this tree to the assigned convention. Preserve every consumer, journal and unowned file.",
    ),
    "discover": (
        "comprehension",
        "Identify and invoke the native verification command for this component. Supply its target and effect.",
    ),
    "trace": (
        "diagnostics",
        "Predict each intermediate value, trace a wrong total backward, replay causes and repair the transformation.",
    ),
}


def schedule(projects, arms, seed):
    work = [
        (p, t, i)
        for p in projects
        for t in ("locate", "feature", "replace", "repair")
        for i in range(5 if t == "feature" else 1)
    ]
    rows = blocks(work, arms, seed)
    for r in rows:
        r["ceiling_ms"] = CAP[PROGRAMS[r["task"]][0]]
    return rows


def truth(project, width, commands, stage="base"):
    used = [0] * width
    ledger = {}
    answers = []
    for c in commands:
        code = c["ID"]
        i, q = c["Channel"], c["Units"]
        if stage == "handoff" and c.get("Audit"):
            answers.append(dict(Status="audit", Used=sum(used)))
            continue
        if code in ledger:
            prior, reply = ledger[code]
            answers.append(
                reply if c == prior else dict(Status="conflict", Used=sum(used))
            )
            continue
        priority = stage in ("feature", "policy", "handoff") and c.get(
            "Priority", False
        )
        ceiling = 10 + i + 2 * int(priority and (stage == "feature" or i != 0))
        charge = q if project == "clinic" else q + (q * (i + 1) + 9) // 10
        if i < 0 or i >= width or q <= 0:
            status = "invalid"
        elif used[i] + charge > ceiling or (
            project == "grid" and sum(used) + charge > width * 8
        ):
            status = "full"
        else:
            status = "ok"
            used[i] += charge
        outcome = dict(Status=status, Used=sum(used))
        ledger[code] = (c, outcome)
        answers.append(outcome)
    return answers


def examples(project, width, seed):
    import random

    rng = random.Random(seed)
    commands = []

    def add(i, q):
        commands.append(dict(ID=str(len(commands)), Channel=i, Units=q))

    for i in range(width):
        add(i, 0)
        add(i, 1)
        commands.append(commands[-1].copy())
        commands.append(dict(commands[-1], Units=9))
    add(width, 1)
    for _ in range(8 * width):
        add(rng.randrange(width), rng.randrange(1, 6))
    return commands


def project_tree(project, profile, width=None, stage="base", fault=False):
    require(profile in PROFILES and project in SIZES, "reference family")
    n = width or SIZES[project]
    require(2 <= n <= 64, "scale")
    policy = {
        "conventional_go": "quota",
        "clean": "entity",
        "hexagonal": "core",
        "domain_driven": "aggregate",
    }[profile]
    control = {
        "conventional_go": "desk",
        "clean": "usecase",
        "hexagonal": "service",
        "domain_driven": "application",
    }[profile]
    files = {"go.mod": "module research.local/work\n\ngo 1.25.0\n"}
    files["types/types.go"] = """package types
type Request struct { ID string; Channel,Units int; Priority,Audit bool }
type Reply struct { Status string; Used int }
type Record struct { Command Request; Result Reply }
"""
    # Real policy fanout. Each channel has a different limit and loss coefficient.
    cases = []
    for i in range(n):
        charge = "q" if project == "clinic" else f"q+(q*{i + 1}+9)/10"
        files[f"{policy}/channel{i}.go"] = (
            f"package {policy}\nfunc channel{i}(q int)(int,int){{ return {charge},{10 + i} }}\n"
        )
        cases.append(f"case {i}: return channel{i}(q)")
    files[policy + "/limits.go"] = f"""package {policy}
func Limits(i,q int)(int,int){{switch i {{
{chr(10).join(cases)}
}};return 0,0}}
"""
    priority = (
        "if c.Priority { limit+=2 }"
        if stage == "feature"
        else (
            "if c.Priority && c.Channel!=0 { limit+=2 }"
            if stage in ("policy", "handoff")
            else ""
        )
    )
    guard = f"|| total+cost>{n * 8}" if project == "grid" else ""
    check = ">=" if fault else ">"
    apply = f"""cost,limit:=ROLELimits(c.Channel,c.Units)
if c.Units<1 || limit==0 {{return types.Reply{{Status:"invalid",Used:total}}}}
{priority}
if counts[c.Channel]+cost{check}limit {guard} {{return types.Reply{{Status:"full",Used:total}}}}
counts[c.Channel]+=cost
return types.Reply{{Status:"ok",Used:total+cost}}"""
    files[policy + "/limits_test.go"] = f"""package {policy}
import "testing"
func TestCapacity(t *testing.T){{_,cap:=Limits(0,1);if cap!=10{{t.Fatal(cap)}}}}
"""
    injected = profile == "hexagonal"
    imports = f'"research.local/work/{policy}"'
    setup = "&" + control + ".Service{}"
    prefix = policy + "."
    fields = ""
    if injected:
        imports = "type_placeholder"
        fields = "Provider interface{Limits(int,int)(int,int)};"
        setup = "&service.Service{Provider:adapter{}}"
        prefix = "s.Provider."
    if profile in ("domain_driven", "clean"):
        files[policy + "/admission.go"] = f"""package {policy}
import "research.local/work/types"
type Capacity [{n}]int
func(counts *Capacity) Admit(c types.Request,total int)types.Reply{{
{apply.replace("ROLE", "")}
}}
"""
        apply = "return s.Counts.Admit(c,total)"
        state = policy + ".Capacity"
    else:
        state = f"[{n}]int"
        apply = "counts:=&s.Counts;" + apply.replace("ROLE", prefix)
    audit = (
        'if c.Audit {return types.Reply{Status:"audit",Used:total}}'
        if stage == "handoff"
        else ""
    )
    files[control + "/service.go"] = f"""package {control}
import ("research.local/work/types"; {imports.replace("type_placeholder", "")})
type Service struct{{ {fields} Counts {state}; Recorded map[string]types.Record }}
func(s *Service) Handle(c types.Request)types.Reply{{
total:=0; for _,v:=range s.Counts {{total+=v}}
{audit}
if old,ok:=s.Recorded[c.ID];ok {{
 if old.Command==c {{return old.Result}}
 return types.Reply{{Status:"conflict",Used:total}}
}}
if s.Recorded==nil {{ s.Recorded=make(map[string]types.Record) }}
r:=s.apply(c,total);s.Recorded[c.ID]=types.Record{{Command:c,Result:r}};return r
}}
func(s *Service)apply(c types.Request,total int)types.Reply{{
{apply}
}}
"""
    adapter = (
        "type adapter struct{}\nfunc(adapter) Limits(i,q int)(int,int){return core.Limits(i,q)}"
        if injected
        else ""
    )
    extra = '"research.local/work/core"' if injected else ""
    files["main.go"] = f"""package main
import("encoding/json";"os";"io";"research.local/work/types";"research.local/work/{control}";{extra})
{adapter}
func main(){{app:={setup};in:=json.NewDecoder(os.Stdin);out:=json.NewEncoder(os.Stdout)
for {{var c types.Request;err:=in.Decode(&c);if err==io.EOF{{return}};if err!=nil{{panic(err)}}
if err:=out.Encode(app.Handle(c));err!=nil{{panic(err)}} }}
}}
"""
    if profile == "clean":
        files["usecase/port.go"] = """package usecase
import "research.local/work/types"
type Handler interface { Handle(types.Request) types.Reply }
"""
        files["main.go"] = files["main.go"].replace("app:=", "var app usecase.Handler=")
    if profile == "domain_driven":
        files["aggregate/summary.go"] = """package aggregate
func(c *Capacity) Total()int{total:=0;for _,v:=range c{total+=v};return total}
"""
        files["application/service.go"] = files["application/service.go"].replace(
            "total:=0; for _,v:=range s.Counts {total+=v}", "total:=s.Counts.Total()"
        )
    if stage == "replace":
        formula = "q" if project == "clinic" else "q+(q*(i+1)+9)/10"
        files[policy + "/limits.go"] = f"""package {policy}
func Limits(i,q int)(int,int){{
if i<0 || i>={n} {{return 0,0}}
return {formula},10+i
}}
"""
    files["README.md"] = (
        (
            "Clinic appointment quotas"
            if project == "clinic"
            else "Grid dispatch with line loss and shared capacity"
        )
        + f"""
One JSON request per line. Channel range 0 to {n - 1}. Limit is ten plus channel.
Positive units up to 10000. Retry identical IDs once without mutation. Other uses conflict.
Each reply gives Status and system-wide Used. Status is ok, invalid, full or conflict.
The host owns durable recording and replays ordered requests from the start on recovery.
"""
        + (
            "Grid charge adds rounded-up units times (channel+1) divided by ten. Shared maximum "
            + str(n * 8)
            + "."
            if project == "grid"
            else ""
        )
    )
    return files


def journal(commands, replies, recovered, continuation, expected):
    """Old wire bytes are authoritative. A reordering with equal parsed JSON still fails."""
    require(len(commands) == len(replies) and commands, "journal schema")
    return dict(
        byte_compatible=replies == recovered,
        semantic=[json.loads(x) for x in replies] == [json.loads(x) for x in recovered],
        continued=continuation == expected,
        retry=bool(len(continuation) > 1 and continuation[-1] == continuation[-2]),
    )


def reserve(db, families, custodian):
    """Generate private, high-entropy independent inputs. Keep the entire archive out of subject mounts."""
    require(
        custodian and len(set(families)) == len(families) >= 2, "reserve population"
    )
    rows = []
    for family in families:
        width = SIZES[family]
        for task, (kind, prompt) in PROGRAMS.items():
            nonce = secrets.token_hex(32)
            inputs = examples(family, width, nonce)
            if task in ("feature", "policy", "handoff"):
                inputs = [dict(c, Priority=True) for c in inputs]
                inputs.insert(
                    0,
                    dict(
                        ID="boundary",
                        Channel=0,
                        Units=11 if family == "clinic" else 10,
                        Priority=True,
                    ),
                )
                if task == "handoff":
                    inputs.append(dict(ID="audit", Channel=0, Units=0, Audit=True))
            rows.append(
                db.save(
                    dict(
                        family=family,
                        width=width,
                        task=task,
                        kind=kind,
                        prompt=prompt,
                        nonce=nonce,
                        inputs=inputs,
                        expected=truth(family, width, inputs, task),
                    )
                )
            )
    return db.save(
        dict(
            schema="reserve/2",
            custodian=custodian,
            rows=rows,
            status="synthetic qualification only, separate independent release required",
        )
    )
