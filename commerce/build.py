"""Project a single treatment. No test truth, private state or other arms."""

from pathlib import Path
import json
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor

from campaigns.archive import fingerprint
from retail.exports import ARMS, goenv, export as retail
from pathlib import PurePosixPath
import hashlib

ROOT = Path(__file__).resolve().parent


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def check(ok, note):
    if not ok:
        raise ValueError(note)


def inventory(src):
    files = {
        p.relative_to(src).as_posix(): dict(bytes=p.stat().st_size, sha256=digest(p))
        for p in sorted(src.rglob("*"))
        if p.is_file()
    }
    check(
        len(files) <= 7936 and sum(x["bytes"] for x in files.values()) <= 117440512,
        "capacity",
    )
    check(len({k.casefold() for k in files}) == len(files), "case collision")
    check(
        max(map(len, files)) <= 165
        and max(x["bytes"] for x in files.values()) <= 3932160,
        "edit reserve",
    )
    return files


def mapping(files):
    modules = {
        PurePosixPath(p).parent for p in files if PurePosixPath(p).name == "go.mod"
    }
    packages = {}
    for path in sorted(files):
        p = PurePosixPath(path)
        if p.suffix != ".go":
            continue
        parent = next((q for q in p.parents if q in modules), None)
        check(parent is not None, "no module")
        target = "./" + str(p.parent.relative_to(parent))
        packages.setdefault(str(parent), {}).setdefault(target, []).append(p.name)
    check(packages and set(packages) == set(map(str, modules)), "module coverage")
    return packages


def environment(cache):
    return dict(
        goenv(),
        GOCACHE=str(cache.absolute()),
        GOPROXY="off",
        GOTELEMETRY="off",
        GOENV="off",
        GOFLAGS="-mod=readonly -buildvcs=false",
    )


def project(arm, dest, cache=None):
    check(arm in ARMS and not dest.exists(), "fresh treatment")
    for source, target in [
        (ROOT / arm, dest / "network"),
        (ROOT / "wire", dest / "network" / "wire"),
    ]:
        for p in sorted(source.rglob("*")):
            check(not p.is_symlink(), "symlink")
            if p.is_file():
                check(p.suffix == ".go" or p.name == "go.mod", p)
                out = target / p.relative_to(source)
                out.parent.mkdir(parents=True, exist_ok=True)
                with out.open("xb") as f:
                    f.write(p.read_bytes())
    if cache:
        retail(cache, "moderate", arm, dest / "orders")
    files = inventory(dest)
    check(
        set(mapping(files)) == ({"network", "orders"} if cache else {"network"}),
        "scope",
    )
    return files


def build(arm, root, cache=None, projection=project):
    base = root / arm
    src = base / "source"
    env = environment(root / "go-cache")
    records = []

    def cmd(module, args, target="windows"):
        begin = time.monotonic()
        result = subprocess.run(
            ["go", *args],
            cwd=src / module,
            env=dict(env, GOOS=target),
            stdout=subprocess.PIPE,
            timeout=300,
            check=True,
        )
        records.append(
            dict(
                command=args, os=target, module=module, seconds=time.monotonic() - begin
            )
        )
        return result.stdout.decode()

    files = projection(arm, src, cache)
    check(cmd("network", ["env", "GOVERSION"]).strip() == "go1.25.0", "toolchain")
    products = {}
    for module in mapping(files):
        cmd(module, ["vet", "./..."])
        tests = cmd(module, ["test", "-count=1", "-json", "./..."])
        (base / (module + "-test.jsonl")).write_text(tests, encoding="utf8")
        graph = cmd(
            module, ["list", "-f", '{{.ImportPath}} {{join .Imports " "}}', "./..."]
        )
        for platform, suffix in (("windows", ".exe"), ("linux", "")):
            binary = base / (module + suffix)
            cmd(module, ["build", "-trimpath", "-o", str(binary), "."], platform)
            products[binary.name] = digest(binary)
        (base / (module + "-imports.txt")).write_text(graph, encoding="utf8")
    check(inventory(src) == files, "drift")
    report = dict(
        files=files, products=products, steps=records, source=fingerprint(files)
    )
    (base / "build.json").write_text(json.dumps(report, indent=2))
    print(arm, len(files), products, flush=True)


if __name__ == "__main__":
    dest = Path(sys.argv[1]).absolute()
    dest.mkdir(parents=True)
    cache = Path(sys.argv[2]).absolute() if len(sys.argv) > 2 else None
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda arm: build(arm, dest, cache), sys.argv[3:] or ARMS))
