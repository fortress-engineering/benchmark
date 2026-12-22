"""Post-closure Go qualification. All source execution stays in cold workers.

Preserve original test files and module metadata. Submit new tests in new
_test.go files. The reviewer still owns fault selection, task scope, semantic
attribution and confirmation that failures represent the intended assertion.
"""

import json
from pathlib import PurePosixPath

from execution.sandbox import InfrastructureError, execute
from trials.workspace import (
    CAPACITY,
    InputError,
    check_tree,
    commands,
    modules,
    require,
)


def _run(db, report, source, argv):
    raw = execute(db, source, argv, 180, capacity=CAPACITY["output"])
    ref = db.save(raw)
    report["receipts"].append(ref)
    if (
        raw["source"] != source
        or raw["command"] != argv
        or raw["reason"] is not None
        or raw["exit"] not in (0, 1, 2)
        or not raw["image"]
        or raw["image"] != report.setdefault("image", raw["image"])
    ):
        raise InfrastructureError(f"incomplete or inconsistent native receipt {ref}")
    return raw


def _objects(text):
    """Read concatenated go list objects or the go test JSON stream in one pass."""

    def strict(pairs):
        obj = dict(pairs)
        require(len(obj) == len(pairs), "duplicate Go field")
        return obj

    decoder = json.JSONDecoder(object_pairs_hook=strict)
    pos = 0
    while pos < len(text):
        if text[pos] in " \n\r\t":
            pos += 1
            continue
        try:
            obj, pos = decoder.raw_decode(text, pos)
        except (ValueError, RecursionError) as exc:
            raise InputError("invalid Go output") from exc
        require(isinstance(obj, dict), "invalid Go record")
        yield obj


def _packages(db, report, source, files, root, targets):
    fields = ["GoFiles", "CgoFiles", "TestGoFiles", "XTestGoFiles", "IgnoredGoFiles"]
    flag = "-json=Dir,ImportPath," + ",".join(fields)
    listing = _run(db, report, source, ["go", "-C", root, "list", flag, *targets])
    require(not listing["exit"], "package discovery failed")
    directories = {str(PurePosixPath(root) / t) for t in targets}
    expected = {
        p
        for p in files
        if p.endswith(".go") and str(PurePosixPath(p).parent) in directories
    }
    packages = {}
    for obj in _objects(listing["stdout"]):
        pkg = obj.get("ImportPath")
        directory = obj.get("Dir")
        require(
            isinstance(pkg, str) and pkg and pkg not in packages, "ambiguous import"
        )
        require(
            isinstance(directory, str)
            and (directory.startswith("/src/") or directory == "/src"),
            "foreign package path",
        )
        path = PurePosixPath(directory).relative_to("/src")
        require(str(path) in directories, "unexpected package")
        directories.remove(str(path))
        packages[pkg] = []
        for field in fields:
            names = obj.get(field, [])
            require(isinstance(names, list), "invalid Go file list")
            for name in names:
                require(
                    isinstance(name, str) and PurePosixPath(name).name == name,
                    "invalid Go file",
                )
                member = str(path / name)
                require(member in expected, "unexpected Go source")
                if field == "IgnoredGoFiles":
                    require(member == WINDOWS_LOCK, "unexpected inactive source")
                else:
                    require(member != WINDOWS_LOCK, "foreign platform enabled")
                expected.remove(member)
                if field in ("TestGoFiles", "XTestGoFiles"):
                    packages[pkg].append(member)
    require(not directories and not expected, "missing package or excluded Go source")
    return packages


def _events(raw, packages, adverse):
    """Require a complete package result and a terminal event for every test."""
    require(
        raw["exit"] == int(adverse),
        "adverse run did not fail" if adverse else "go test failed",
    )
    started, finished = set(), {}
    for event in _objects(raw["stdout"]):
        action, pkg, name = event.get("Action"), event.get("Package"), event.get("Test")
        require(
            not event.get("FailedBuild") and isinstance(pkg, str) and pkg in packages,
            "build failure or foreign package",
        )
        require(name is None or (isinstance(name, str) and name), "invalid test name")
        key = pkg, name
        if action == "output":
            continue
        if name is not None:
            require(
                (pkg, None) in started and (pkg, None) not in finished,
                "test outside package",
            )
        if action in ("pause", "cont"):
            require(
                name and key in started and key not in finished,
                "unstarted parallel test",
            )
        elif action == ("start" if name is None else "run"):
            require(key not in started, "duplicate test")
            started.add(key)
        else:
            require(
                action in ("pass", "fail", "skip")
                and key in started
                and key not in finished,
                "invalid test result",
            )
            require(adverse or action != "fail", "failed test")
            finished[key] = action
    require(started == finished.keys(), "unfinished test")
    failures = {p for (p, name), value in finished.items() if name and value == "fail"}
    for pkg, paths in packages.items():
        state = finished.pop((pkg, None), None)
        require(
            state == ("fail" if pkg in failures else "pass" if paths else "skip"),
            "incomplete or inconsistent package outcome",
        )
    return finished


def _suite(db, report, source, files, target=None):
    mapping = modules(files)
    require(report["module"] in mapping, "missing target module")
    events, packages, seen = {}, {}, set()
    for root, targets in mapping.items():
        if target is not None and root != target:
            continue
        require(all("..." not in t for t in targets), "nonliteral Go package path")
        listing = _packages(db, report, source, files, root, targets)
        require(not seen.intersection(listing), "duplicate import path")
        seen.update(listing)
        packages[root] = listing
    if target is None:
        for op in ("build", "vet"):
            for argv in commands(files, op):
                require(not _run(db, report, source, argv)["exit"], f"go {op} failed")
    for argv in commands(files, "test"):
        root = argv[2]
        if target is not None and root != target:
            continue
        argv.insert(4, "-json")
        raw = _run(db, report, source, argv)
        events.update(_events(raw, packages[root], target is not None))
    return packages, events


# The parser's own snapshot contains only trusted Go source. Submitted bytes
# are inert .txt inputs, so comments, literals and methods cannot name a test.
PARSER = b"""package main

import (
    "encoding/json"
    "go/ast"
    "go/parser"
    "go/token"
    "os"
    "path/filepath"
    "strings"
    "unicode"
    "unicode/utf8"
)

func main() {
    names, err := filepath.Glob("*.txt")
    if err != nil { panic(err) }
    out := json.NewEncoder(os.Stdout)
    for _, path := range names {
        f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
        if err != nil { panic(err) }
        tests := []string{}
        for _, d := range f.Decls {
            fn, ok := d.(*ast.FuncDecl)
            if !ok || fn.Recv != nil || fn.Body == nil { continue }
            suffix, test := strings.CutPrefix(fn.Name.Name, "Test")
            first, _ := utf8.DecodeRuneInString(suffix)
            if test && !unicode.IsLower(first) {
                tests = append(tests, fn.Name.Name)
            }
        }
        if err := out.Encode(map[string]any{"file": path, "tests": tests}); err != nil {
            panic(err)
        }
    }
}
"""


def _declarations(db, report, additions, packages):
    files = {digest + ".txt": digest for digest in additions.values()}
    parser = db.save(
        dict(
            schema="snapshot/1",
            files={
                "main.go": db.put(PARSER),
                "go.mod": db.put(b"module declarations\n\ngo 1.22\n"),
                **files,
            },
        )
    )
    raw = _run(db, report, parser, ["go", "-C", ".", "run", "."])
    if raw["exit"]:
        raise InfrastructureError("test declaration parser failed")
    by_file = {}
    try:
        for row in _objects(raw["stdout"]):
            name, tests = row["file"], row["tests"]
            require(name in files and name not in by_file, "unexpected parser input")
            require(
                isinstance(tests, list)
                and all(isinstance(t, str) and t.startswith("Test") for t in tests),
                "invalid declaration list",
            )
            by_file[name] = tests
    except (InputError, KeyError, TypeError) as exc:
        raise InfrastructureError("invalid test declaration census") from exc
    if by_file.keys() != files.keys():
        raise InfrastructureError("incomplete test declaration census")
    tests = {}
    for root, listing in packages.items():
        for pkg, paths in listing.items():
            for p in paths:
                if p not in additions:
                    continue
                for name in by_file[additions[p] + ".txt"]:
                    require(name != "TestMain", "replacement test harness")
                    require((pkg, name) not in tests, "ambiguous test declaration")
                    tests[pkg, name] = (root, p)
    return tests


WINDOWS_LOCK = "network/wire/lock_windows.go"


def _metadata(files):
    return {
        p: key
        for p, key in files.items()
        if p == WINDOWS_LOCK
        or PurePosixPath(p).name in {"go.mod", "go.sum", "go.work", "go.work.sum"}
    }


def _check(db, files):
    check_tree(files, {k: db.path(k).stat().st_size for k in set(files.values())})


def assess(db, baseline, candidate, adverse, module):
    """Assess a submission against a healthy baseline and a reviewed fault.

    Invalid solutions return negative gates. Infrastructure faults, capacity
    incidents and invalid controls interrupt grading. There is no retry.
    """
    report = dict(
        schema="native-go/1",
        baseline=baseline,
        candidate=candidate,
        adverse=adverse,
        module=module,
        passed=False,
        sensitive=False,
        receipts=[],
        witnesses=[],
        reason=None,
    )
    before = db.snapshot(baseline)
    faulty = before if adverse == baseline else db.snapshot(adverse)
    try:
        _check(db, before)
        if adverse != baseline:
            _check(db, faulty)
            require(module in modules(faulty), "adverse target missing")
            require(_metadata(before) == _metadata(faulty), "adverse module drift")
        expected, old = _suite(db, report, baseline, before)
        require(any(v == "pass" for v in old.values()), "empty baseline test suite")
    except InputError as exc:
        raise InfrastructureError(f"invalid native control: {exc}") from exc
    if candidate == baseline:
        report.update(passed=True, reason="no new target test")
        return report
    after = db.snapshot(candidate)
    try:
        _check(db, after)
        require(_metadata(before) == _metadata(after), "modified Go metadata")
        require(
            all(
                after.get(p) == key
                for p, key in before.items()
                if p.endswith("_test.go")
            ),
            "modified baseline tests",
        )
        additions = {
            p: key
            for p, key in after.items()
            if p.endswith("_test.go") and p not in before
        }
        packages, clean = _suite(db, report, candidate, after)
        for root, listing in expected.items():
            require(listing.keys() <= packages[root].keys(), "lost baseline package")
        require(old.items() <= clean.items(), "lost or changed baseline test outcome")
        require(
            all(state == "pass" or key in old for key, state in clean.items()),
            "skipped introduced test",
        )
        declared = _declarations(db, report, additions, packages) if additions else {}
        require(
            all(clean.get(k) == "pass" and k not in old for k in declared),
            "unexecuted or pre-existing test",
        )
        report["passed"] = True
        introduced = {k: path for k, (root, path) in declared.items() if root == module}
        require(introduced, "no new target test")
        overlay = {
            p: additions[p]
            for paths in packages[module].values()
            for p in paths
            if p in additions
        }
        require(not overlay.keys() & faulty.keys(), "adverse test collision")
        replay = faulty | overlay
        _check(db, replay)
        source = db.save(dict(schema="snapshot/1", files=replay))
        report["replay"] = source
        require(source != candidate, "identical adverse source")
        observed, outcomes = _suite(db, report, source, replay, module)
        require(
            all(k in outcomes for k in old if k[0] in expected[module]),
            "incomplete adverse test roster",
        )
        for (pkg, name), path in sorted(introduced.items()):
            require(
                path in observed[module].get(pkg, [])
                and outcomes.get((pkg, name)) in ("pass", "fail"),
                "missing adverse test or changed attribution",
            )
            if outcomes.get((pkg, name)) == "fail":
                report["witnesses"].append([pkg, name, path])
        require(report["witnesses"], "no introduced test failed")
        report["sensitive"] = True
    except InputError as exc:
        report["reason"] = str(exc)
    return report
