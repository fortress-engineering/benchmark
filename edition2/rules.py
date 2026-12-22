"""Independent finite witness checks, intentionally limited to qualification fixtures.

No generic syntax classifier or product verdict. Each predicate sees observations only.
"""

import re
from collections import Counter
from edition2.checkpoints import require


def dag(edges):
    outgoing = {}
    for edge in edges:
        a, b = edge.split(">")
        outgoing.setdefault(a, set()).add(b)
        outgoing.setdefault(b, set())
    while outgoing:
        leaves = {node for node, targets in outgoing.items() if not targets}
        if not leaves:
            return False
        outgoing = {
            node: targets - leaves
            for node, targets in outgoing.items()
            if node not in leaves
        }
    return True


def detector(control):
    if control["support"] == "excluded":
        return "NA"
    if control["support"] == "outside":
        return "UNSUPPORTED"
    x = control["witness"]
    if x is None:
        return "UNKNOWN"
    rule = control["rule"]
    if rule == "STD-ID-001":
        ok = bool(re.fullmatch("[A-Z]+(-[A-Z0-9]+)+", x))
    elif rule == "ARCH-DEPENDENCY-001":
        ok = dag(x)
    elif rule == "ARCH-REALIZATION-001":
        ok = {e.replace("alias_c", "c") for e in x} <= {"a>b"}
    elif rule == "ARCH-SEMANTIC-001":
        ok = all(op.split(".")[-1] == "read" for op in x)
    elif rule == "BEHAVIOR-FLOW-001":
        ok = x.count("trigger") == 1 and x[-1] == "exit"
    elif rule == "BEHAVIOR-REALIZATION-001":
        ok = x == ["approve", "post"]
    elif rule == "BEHAVIOR-BYPASS-001":
        ok = all("guard" in x[:i] for i, event in enumerate(x) if event == "save")
    elif rule == "PROGRAM-DOMAIN-001":
        ok = x >= 0
    elif rule == "PROGRAM-STATE-001":
        ok = all(
            "open" in x[:i] and "close" not in x[:i]
            for i, event in enumerate(x)
            if event == "alias.use"
        )
    elif rule == "PROGRAM-EFFECT-001":
        ok = set(x) <= {"local"}
    elif rule == "PROGRAM-INFOFLOW-001":
        ok = all("release" in x[:i] for i, target in enumerate(x) if target == "public")
    elif rule == "PROGRAM-ENVIRONMENT-001":
        ok = x[-1] == "return" and "crash" not in x
    elif rule == "PROGRAM-RETRY-001":
        ok = Counter(x) == Counter({"a": 1})
    elif rule == "PROGRAM-RECOVERY-001":
        ok = set(x) == {"a"}
    elif rule == "ARCH-OWNERSHIP-001":
        ok = len(set(x)) == 1
    elif rule == "TEST-TRACEABILITY-001":
        ok = x.count("R1") == 1
    elif rule == "TEST-BOUNDARY-001":
        ok = x.split("/") == ["sales", "testing"]
    elif rule == "REPO-MODULE-001":
        ok = bool(re.fullmatch("[a-z][a-z0-9]*(_[a-z0-9]+)*", x))
    elif rule == "REPO-DOCS-001":
        ok = x == "_docs/code.md"
    elif rule == "REPO-REFERENCE-001":
        ok = "/" not in x
    elif rule == "SOURCE-PROFILE-001":
        ok = x != "supported"
    elif rule == "SOURCE-ARTIFACT-001":
        ok = len(set(x)) == 1
    elif rule == "CONTRACT-COHERENCY-001":
        ok = x.split("_")[-1] == "v1"
    else:
        raise ValueError("unsupported rule edition")
    return "PASS" if ok else "FAIL"


def evaluate_cases(cases, evaluator):
    outputs = {}
    for key, row in cases.items():
        actual = evaluator(row["case"])
        require(actual == row["truth"], "control failure " + row["case"]["rule"])
        outputs[key] = actual
    return outputs
