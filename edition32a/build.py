"""Isolated source projection and offline build receipts. Trusted references only."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor

ROOT = Path(__file__).resolve().parent
ARMS = ("conventional_go","hexagonal","clean","domain_driven")


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def check(ok, note):
    if not ok:
        raise ValueError(note)


def export(arm, dest):
    check(arm in ARMS and not dest.exists(), "fresh export")
    for src, prefix in [(ROOT/arm, dest), (ROOT/"wire",dest/"wire")]:
        for p in src.rglob("*"):
            check(not p.is_symlink(), "link")
            if p.is_dir():
                continue
            check(p.name=="go.mod" or p.suffix==".go" and not p.name.endswith("_test.go"), p)
            target=prefix / p.relative_to(src)
            target.parent.mkdir(exist_ok=True,parents=True)
            shutil.copyfile(p,target)
    return inventory(dest)


def inventory(src):
    files={p.relative_to(src).as_posix():dict(bytes=p.stat().st_size,sha256=digest(p))
           for p in sorted(src.rglob("*")) if p.is_file()}
    check(len(files)<=7936 and sum(x["bytes"] for x in files.values())<=117440512,"capacity")
    check(len({k.casefold() for k in files})==len(files),"case collision")
    check(max(map(len,files))<=165 and max(x["bytes"] for x in files.values())<=3932160,"edit reserve")
    return files


def build(folder,arm):
    start=time.perf_counter()
    base=folder/arm
    src=base/"source"
    files=export(arm,src)
    logs=[]
    def go(*cmd, target="windows"):
        env=dict(os.environ,GOPROXY="off",GOWORK="off",GOTOOLCHAIN="go1.25.0",
                 GOCACHE=str(folder/"cache"),CGO_ENABLED="0",GOOS=target,GOMAXPROCS="3")
        begin=time.perf_counter()
        p=subprocess.run(["go",*cmd],env=env,cwd=src,check=True,stdout=subprocess.PIPE,timeout=300)
        logs.append(dict(command=cmd,os=target,elapsed=time.perf_counter()-begin))
        return p.stdout.decode().strip()
    check(go("env","GOVERSION")=="go1.25.0","wrong version")
    go("vet","./...")
    graph=go("list","-f",'{{.ImportPath}} {{join .Imports " "}}',"./...").splitlines()
    for target,file in (("windows","app.exe"),("linux","app")):
        go("build","-mod=readonly","-buildvcs=false","-trimpath","-o",str(base/file),".",target=target)
    check(files==inventory(src),"source changed")
    result=dict(files=files,dependencies=graph,windows=digest(base/"app.exe"),
                linux=digest(base/"app"),steps=logs,elapsed=time.perf_counter()-start)
    (base/"build.json").write_text(json.dumps(result,indent=2))
    print(arm,len(files),result["elapsed"],flush=True)


def matrix(dest):
    dest.mkdir(parents=True)
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda arm:build(dest,arm),ARMS))


if __name__=="__main__":
    matrix(Path(sys.argv[1]).resolve())
