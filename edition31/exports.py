"""Materialize just one 3.1 treatment. No Go source synthesis or history."""

import subprocess
import sys
from pathlib import Path

from edition2.checkpoints import require
from edition3.exports import SCALES, goenv
from edition3.exports import render as previous

ROOT = Path(__file__).resolve().parent


def render(cache, scale, arm):
    files = previous(cache, scale, arm)
    for stage in SCALES[: SCALES.index(scale) + 1]:
        for owner in ("shared", arm):
            layer = ROOT / stage / owner
            for file in sorted(layer.rglob("*.go")):
                name = file.relative_to(layer).as_posix()
                require(name not in files, "duplicate path " + name)
                files[name] = file.read_text(encoding="utf8").encode()
            edits = layer / "edits.txt"
            if edits.exists():
                for edit in edits.read_text(encoding="utf8").rstrip().split("\n@@ "):
                    name, fragment = edit.split("\n", 1)
                    old, new = fragment.split("\n=>\n")
                    require(
                        old and files[name].count(old.encode()) == 1,
                        "ambiguous hunk " + name + " " + old,
                    )
                    files[name] = files[name].replace(old.encode(), new.encode())
        guide = ROOT / stage / "guide.md"
        if guide.exists():
            files["README.md"] += b"\n" + guide.read_text(encoding="utf8").encode()
    return files


def export(cache, scale, arm, dest):
    dest = Path(dest)
    files = render(cache, scale, arm)
    dest.mkdir(parents=True, exist_ok=False)
    for name, raw in files.items():
        path = dest / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(raw)
    subprocess.run(
        ["go", "fmt", "./..."], cwd=dest, env=goenv(), check=True, capture_output=True
    )
    return dest


if __name__ == "__main__":
    export(*sys.argv[1:])
