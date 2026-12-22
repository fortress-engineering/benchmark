"""Lossless cumulative exports. Baselines never include instruments or competing trees."""

import os
import re
import subprocess
from pathlib import Path
from zipfile import ZipFile

from campaigns.archive import identity
from edition2.checkpoints import require

ROOT = Path(__file__).resolve().parent
SCALES = ("small", "moderate", "large", "enterprise")
ARMS = ("conventional_go", "hexagonal", "clean", "domain_driven")
PINS = {
    "address": (
        "addressing",
        "164051e14fde8e2805096035c83964f36af22e62",
        "517068d35f696b3d4f1fa674cca52b76217e8770ca5d99242fd790f8eea0d172",
    ),
    "intl": (
        "intl",
        "53c23d309739d2f460da4832517473fe3eee8036",
        "d506ea2939b9af554c4a4bf276cb2adc087fd7be7f5a4c6a5c029ea701add4e9",
    ),
}
LOCAL = "CA US MX GB IE ES IT AU JP IN".split()
LANGS = "en es fr it ja de en-CA en-AU es-MX fr-CA hi pt".split()
REGIONAL = "en es fr it ja de hi pt da nl sv bn fi pl tr ko zh ru el he ar th cs uk vi id hu ro ms ta te ur gu mr fa fil sw de-CH fr-CA en-CA en-AU es-MX es-AR pt-PT zh-Hant".split()


def selected(level, kind, key):
    if kind == "subdivision":
        return key in LOCAL if level == 1 else (level == 3 or key[:2] != "CN")
    if level == 1:
        return kind == "country" and key in LANGS
    return level == 3 or (kind in ("country", "currency") and key in REGIONAL)


def resources(cache, level):
    if not level:
        return {}
    result = {}
    for name, (repo, commit, digest) in PINS.items():
        if name == "intl" and level == 1:
            continue
        archive = Path(cache) / (name + ".zip")
        require(identity(archive.read_bytes()) == digest, "bad release " + name)
        with ZipFile(archive) as z:
            prefix = f"{repo}-{commit}/"
            result[f"internal/tables/LICENSE-{name}"] = z.read(prefix + "LICENSE")
            for file in z.namelist():
                m = re.fullmatch(
                    prefix
                    + r"resources/(country|subdivision|currency|language)/([a-zA-Z0-9_-]+)\.json",
                    file,
                )
                if m and selected(level, *m.groups()):
                    result[
                        "internal/tables/" + file.removeprefix(prefix + "resources/")
                    ] = z.read(file)
    if level == 3:
        require(len(result) == 1267, "missing upstream tables")
    return result


def goenv():
    return dict(
        os.environ,
        GOTOOLCHAIN="go1.25.0",
        GOWORK="off",
        GOFLAGS="-mod=readonly",
        GOMAXPROCS="2",
        CGO_ENABLED="0",
    )


def render(cache, scale, arm):
    require(scale in SCALES and arm in ARMS, "unknown treatment")
    level = SCALES.index(scale)
    src = ROOT.parent / "implementations" / arm
    files = {
        p.relative_to(src).as_posix(): p.read_text(encoding="utf8")
        for p in sorted(src.rglob("*"))
        if p.is_file()
    }
    for stage in SCALES[1 : level + 1]:
        for owner in ("shared", arm):
            layer = ROOT / stage / owner
            for p in sorted(layer.rglob("*.go")):
                k = p.relative_to(layer).as_posix()
                require(k not in files, "ambiguous source")
                files[k] = p.read_text(encoding="utf8")
            edits = layer / "edits.txt"
            if edits.exists():
                for edit in edits.read_text(encoding="utf8").rstrip().split("\n@@ "):
                    path, old, new = (
                        edit.split("\n", 1)[0],
                        *edit.split("\n", 1)[1].split("\n=>\n"),
                    )
                    require(
                        old and files[path].count(old) == 1,
                        "bad hunk " + path + " " + old,
                    )
                    files[path] = files[path].replace(old, new)
        files["README.md"] += "\n" + (ROOT / stage / "guide.md").read_text(
            encoding="utf8"
        )
    return {**{k: v.encode() for k, v in files.items()}, **resources(cache, level)}


def export(cache, scale, arm, dest):
    dest = Path(dest)
    dest.mkdir(parents=True, exist_ok=False)
    for key, raw in render(cache, scale, arm).items():
        p = dest / key
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(raw)
    subprocess.run(
        ["go", "fmt", "./..."],
        cwd=dest,
        env=goenv(),
        check=True,
        stdout=subprocess.PIPE,
    )
    return dest


if __name__ == "__main__":
    import sys

    export(*sys.argv[1:])
