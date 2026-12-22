"""Typed census on immutable exports. Never import or run measured code."""

import ast
import csv
import io
import json
import re
import subprocess
import tokenize
import unicodedata
from collections import Counter, defaultdict
from math import ceil
from pathlib import Path, PurePosixPath

from campaigns.archive import canonical, identity, fingerprint
from evaluation.intrinsic import naming, graph, inspect_go, words
from edition2.agreement import ratio
from edition2.checkpoints import require

ROLES = {
    "production",
    "testing",
    "documentation",
    "configuration",
    "metadata",
    "data",
    "contract",
    "tooling",
}
ORIGINS = {"authored", "generated", "vendored"}


def describe(values):
    data = sorted(values)
    return dict(
        values=data,
        mean=ratio(sum(data), len(data)),
        **{
            "p" + str(p): data[ceil(len(data) * p / 100) - 1] if data else None
            for p in (50, 90, 95, 100)
        },
    )


def python_info(text):
    tree = ast.parse(text)
    imports = []
    functions = []
    statements = list(n for n in ast.walk(tree) if isinstance(n, ast.stmt))
    declarations = (
        ast.ClassDef,
        ast.FunctionDef,
        ast.AsyncFunctionDef,
        ast.Import,
        ast.ImportFrom,
    )
    for n in statements:
        if isinstance(n, ast.Import):
            imports.extend(alias.name for alias in n.names)
        if isinstance(n, ast.ImportFrom):
            imports.append("." * n.level + (n.module or ""))
        if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)):
            nodes = list(n.body)
            score = 1
            for sub in nodes:
                if isinstance(
                    sub,
                    (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda),
                ):
                    continue
                nodes.extend(ast.iter_child_nodes(sub))
                if isinstance(
                    sub,
                    (
                        ast.If,
                        ast.IfExp,
                        ast.While,
                        ast.For,
                        ast.AsyncFor,
                        ast.ExceptHandler,
                        ast.comprehension,
                        ast.match_case,
                    ),
                ):
                    score += 1
                if isinstance(sub, ast.BoolOp):
                    score += len(sub.values) - 1
            functions.append(dict(Name=n.name, Line=n.lineno, Complexity=score))
    comments = sum(
        len(t.string.encode())
        for t in tokenize.generate_tokens(io.StringIO(text).readline)
        if t.type == tokenize.COMMENT
    )
    return dict(
        Imports=imports,
        Functions=functions,
        CommentBytes=comments,
        Logical=len(statements),
        Executable=sum(
            not isinstance(n, declarations)
            and not (
                isinstance(n, ast.Expr)
                and isinstance(n.value, ast.Constant)
                and isinstance(n.value.value, str)
            )
            for n in statements
        ),
    )


def compilers(dest):
    base = Path(__file__).resolve().parent
    for name, path in [
        ("parser", base.parent / "evaluation/go_inventory"),
        ("composition", base / "composition.go"),
    ]:
        subprocess.run(
            [
                "go",
                "build",
                "-o",
                str(dest / (name + ".exe")),
                str(path) if path.is_file() else ".",
            ],
            cwd=path.parent if path.is_file() else path,
            check=True,
        )
    return dest


def census(
    root,
    manifest,
    programs=None,
    verified=None,
    obligations=None,
    queries=(),
    prefix="",
    budget=260,
    plugins=None,
):
    root = Path(root).resolve(strict=True)
    entries = list(root.rglob("*"))
    require(
        all(
            not p.is_symlink()
            and not p.is_junction()
            and ".git" not in p.parts
            and (p.is_dir() or p.is_file())
            for p in entries
        ),
        "unsafe export",
    )
    files = {
        p.relative_to(root).as_posix(): p.read_bytes() for p in entries if p.is_file()
    }
    require(files and files.keys() == manifest.keys(), "unclassified inventory")
    paths = sorted(files)
    go = [k for k in paths if k.endswith(".go")]
    metadata = {}
    if go:
        require(programs, "Go analyzer required")
        metadata = inspect_go(root, go, programs / "parser.exe")
        for name, info in inspect_go(root, go, programs / "composition.exe").items():
            metadata[name].update(info)
    modules = {}
    for k, data in files.items():
        if PurePosixPath(k).name == "go.mod":
            match = re.search(r"(?m)^module\s+(\S+)", data.decode())
            require(match, "missing module path")
            modules[PurePosixPath(k).parent] = match[1].strip('"')
    roles, origins, totals = Counter(), Counter(), Counter()
    choices, aliases, windows = defaultdict(set), defaultdict(list), defaultdict(list)
    details, nodes, imports, functions = {}, {}, defaultdict(set), []
    for k in paths:
        raw = files[k]
        role, origin = manifest[k]
        require(role in ROLES and origin in ORIGINS, "unknown role")
        roles[role] += len(raw)
        origins[origin] += len(raw)
        totals[origin + "/" + role] += len(raw)
        p = PurePosixPath(k)
        for i, part in enumerate(p.parts):
            choices["/".join(p.parts[:i])].add(part)
        aliases[" ".join(words(unicodedata.normalize("NFC", p.stem)))].append(k)
        units = len((prefix + k).encode("utf-16-le")) // 2
        info = dict(
            origin=origin,
            role=role,
            bytes=len(raw),
            sha256=identity(raw),
            utf16_units=units,
            path_risk=units >= budget,
            component_risk=any(len(part.encode()) > 255 for part in p.parts),
        )
        details[k] = info
        try:
            text = raw.decode()
        except UnicodeDecodeError:
            info["parse"] = "binary or unsupported"
            continue
        info["characters"] = len(text)
        if p.suffix == ".py":
            metadata[k] = python_info(text)
        elif p.suffix in (plugins or {}):
            metadata[k] = plugins[p.suffix](text)
        elif role == "data" and p.suffix in (".json", ".csv"):
            records = (
                json.loads(text)
                if p.suffix == ".json"
                else list(csv.DictReader(io.StringIO(text)))
            )
            info["records"] = (
                len(records) if isinstance(records, (list, dict)) else None
            )
        if k in metadata:
            source = metadata[k]
            info["analysis"] = source
            if role == "production":
                functions.extend(f["Complexity"] for f in source["Functions"])
                owner = str(p.parent)
                if p.suffix == ".go":
                    parent = next((q for q in p.parents if q in modules), None)
                    require(parent is not None, "unmapped Go module")
                    unit = (
                        modules[parent] + "/" + str(p.parent.relative_to(parent))
                    ).removesuffix("/.")
                else:
                    unit = ".".join(p.with_suffix("").parts).removesuffix(".__init__")
                    owner = k
                require(
                    unit not in nodes or nodes[unit] == owner, "ambiguous local import"
                )
                nodes[unit] = owner
                imports[owner].update(source["Imports"])
        elif role in ("production", "testing", "tooling"):
            info["parse"] = "unsupported"
        lines = [" ".join(line.split()) for line in text.splitlines() if line.strip()]
        if role in ("production", "testing", "documentation", "contract"):
            for i in range(len(lines) - 4):
                windows[fingerprint(lines[i : i + 5])].append((k, i))
    edges = {(a, nodes[b]) for a in imports for b in imports[a] if b in nodes}
    hops = weight = 0
    for a, b, w in queries:
        require(a in files and b in files and w > 0, "query")
        pa, pb = a.split("/"), b.split("/")
        n = next(
            (i for i, (u, v) in enumerate(zip(pa, pb)) if u != v), min(len(pa), len(pb))
        )
        hops += w * (len(pa) + len(pb) - 2 * n)
        weight += w
    required = set(obligations or [])
    require(len(required) == len(obligations or []), "duplicate obligation")
    complete = required and required == set(verified or [])
    statements = sum(
        d["analysis"]["Executable"]
        for d in details.values()
        if "analysis" in d and d["role"] == "production"
    )
    return dict(
        schema="inventory/2",
        files=details,
        content_bytes=sum(roles.values()),
        listing_bytes=len(canonical(paths)),
        roles=dict(roles),
        origins=dict(origins),
        footprint=dict(totals),
        obligations=sorted(required),
        missing=sorted(required - set(verified or [])),
        density={k: v / len(required) if complete else None for k, v in totals.items()},
        naming=naming(paths),
        ambiguity=[v for v in aliases.values() if len(v) > 1],
        breadth={k: len(v) for k, v in sorted(choices.items())},
        weighted_hops=ratio(hops, weight),
        path_chars=describe(map(len, paths)),
        repeated_windows={k: v for k, v in windows.items() if len(v) > 1},
        topology=graph(nodes.values(), edges),
        external_or_unknown=sorted(
            {b for a in imports for b in imports[a] if b not in nodes}
        ),
        complexity=describe(functions),
        decisions_per_statement=ratio(sum(f - 1 for f in functions), statements),
    )


def change(old, new, lineage, affected, owners, claims, manual_minutes):
    a, b = old["files"], new["files"]
    touched = {
        p
        for p in a.keys() | b.keys()
        if a.get(p, {}).get("sha256") != b.get(p, {}).get("sha256")
    }
    require(
        len(set(lineage.values())) == len(lineage)
        and all(
            x in a and x not in b and y in b and y not in a for x, y in lineage.items()
        ),
        "lineage",
    )
    authored = {p for p in touched if (b.get(p) or a[p])["origin"] == "authored"}
    unknown = authored - owners.keys()
    unrelated = {
        p for p in authored - unknown if not set(owners[p]).intersection(affected)
    }
    return dict(
        paths=sorted(touched),
        moves=lineage,
        unclear=sorted(unknown),
        spread=len({o for p in authored - unknown for o in owners[p]}),
        unrelated=sorted(unrelated),
        scope=ratio(len(unrelated), len(authored)) if not unknown else None,
        amplification=ratio(len(authored), len(affected)),
        manual_minutes=manual_minutes,
        facts=dict(Counter(claims.values())),
        generated_churn=sum(
            (b.get(p) or a[p])["origin"] == "generated" for p in touched
        ),
    )
