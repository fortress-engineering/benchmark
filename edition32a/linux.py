"""Replay the deterministic non-racing portfolio against a local Linux worker."""
import json
import shutil
import subprocess
import sys
from pathlib import Path

from .build import ARMS, check, digest
from .qualification import portfolio, truth


def run(build, root):
    root.mkdir(parents=True)
    image=subprocess.check_output(["docker","image","inspect","golang:1.25","-f","{{.Id}}"],text=True).strip()
    for arm in ARMS:
        folder=root/arm
        folder.mkdir()
        shutil.copyfile(build/arm/"app",folder/"app")
        check(digest(folder/"app")==json.loads((build/arm/"build.json").read_bytes())["linux"],"binary")
        expected=[]
        for i,(_,seq) in enumerate(portfolio()):
            with (folder/f"{i:03d}.in").open("w",newline="\n") as stream:
                for c,(view,call) in zip(seq,truth(seq),strict=True):
                    print(json.dumps({k:v for k,v in c.items() if k!="Fault"}),file=stream)
                    if call:
                        verb,key,amount,reply=call
                        expected.append(dict(Verb=verb,Key=key,Amount=amount))
                        print(json.dumps(reply),file=stream)
                    expected.append(view)
        script='set -eu; for f in /ref/*.in; do mkdir /tmp/"${f##*/}"; cd /tmp/"${f##*/}"; /ref/app < "$f"; done'
        raw=subprocess.check_output(["docker","run","--rm","--pull=never","--network=none",
            "--cap-drop=ALL","--security-opt=no-new-privileges","--read-only","--user=65534:65534",
            "--pids-limit=64","--memory=256m","--tmpfs=/tmp:rw,noexec,nosuid,size=32m",
            "--mount",f"type=bind,source={folder},target=/ref,readonly",image,"sh","-c",script],timeout=120)
        check([json.loads(x) for x in raw.splitlines()]==expected,"Linux mismatch")
        (root/(arm+".jsonl")).write_bytes(raw)
        print(arm,image,len(expected),flush=True)


if __name__=="__main__":
    run(*(Path(p).resolve() for p in sys.argv[1:]))
