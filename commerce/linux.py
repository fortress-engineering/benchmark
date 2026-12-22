"""Offline Linux replay using the existing read-only worker."""

from pathlib import Path
import json
import io
import tarfile
import sys
import subprocess
from .build import ARMS, check, digest
from .qualification import compare
from .scale import portfolio
from .collisions import history
from .recovery import encode


def linux(build, out, expected=None):
    out.mkdir(parents=True)
    image = subprocess.check_output(
        ["docker", "image", "inspect", "golang:1.25", "-f", "{{.Id}}"], text=True
    ).strip()
    check(image.startswith("sha256:"), "local image")
    results = {}
    if expected is None:
        expected = {name: (seq, history(seq)) for name, seq in portfolio()}
    for arm in ARMS:
        base = out / arm
        base.mkdir()
        binary = build / arm / "network"
        check(
            digest(binary)
            == json.loads((build / arm / "build.json").read_bytes())["products"][
                "network"
            ],
            "binary identity",
        )
        # Stream fixed paths once. No host mounts or shared stores.
        bundle = io.BytesIO()
        with tarfile.open(fileobj=bundle, mode="w") as tar:
            for i, (seq, _) in enumerate(expected.values()):
                data = encode(seq)
                entry = tarfile.TarInfo(f"{i:04}.in")
                entry.size = len(data)
                tar.addfile(entry, io.BytesIO(data))
            tar.add(binary, arcname="app")
        script = 'set -eu; cd /worker; tar -xf -; chmod 500 app; for f in /worker/*.in; do mkdir /tmp/"${f##*/}"; cd /tmp/"${f##*/}"; /worker/app < "$f"; done'
        raw = subprocess.check_output(
            [
                "docker",
                "run",
                "--rm",
                "--pull=never",
                "--network=none",
                "--cap-drop=ALL",
                "--security-opt=no-new-privileges",
                "--read-only",
                "--user=65534:65534",
                "--pids-limit=64",
                "--memory=384m",
                "--tmpfs=/tmp:rw,noexec,nosuid,size=224m",
                "-i",
                "--tmpfs=/worker:rw,exec,nosuid,nodev,size=64m",
                image,
                "sh",
                "-c",
                script,
            ],
            input=bundle.getvalue(),
            timeout=900,
        )
        rows = [json.loads(x) for x in raw.splitlines()]
        offset = 0
        log = out / (arm + ".jsonl")
        log.write_bytes(raw)
        for name, (seq, want) in expected.items():
            compare((arm, name), seq, want, rows[offset : offset + len(seq)])
            offset += len(seq)
        check(offset == len(rows), "trailing data")
        results[arm] = dict(
            binary=digest(binary), history=digest(log), observations=offset
        )
        print(arm, offset, image, flush=True)
    (out / "report.json").write_text(json.dumps(dict(image=image, arms=results)))


if __name__ == "__main__":
    linux(*(Path(p).absolute() for p in sys.argv[1:3]))
