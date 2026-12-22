"""Export one complete retail source tree with its authenticated operating data."""

import argparse
import io
import os
from pathlib import Path
import re
from urllib.request import urlopen
from zipfile import ZipFile

from campaigns.archive import identity

ROOT = Path(__file__).resolve().parent
SCALES = ("small", "moderate")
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


def goenv():
    """Require an already installed toolchain and standard library."""
    return dict(
        os.environ,
        GOTOOLCHAIN="go1.25.0",
        GOWORK="off",
        GOFLAGS="-mod=readonly",
        GOMAXPROCS="2",
        CGO_ENABLED="0",
        GOENV="off",
        GOPROXY="off",
        GOVCS="*:off",
        GOTELEMETRY="off",
    )


def verify(raw, digest, name):
    if identity(raw) != digest:
        raise ValueError("unrecognized archive " + name)
    return raw


def acquire(cache):
    """Only this explicit operation may contact upstream."""
    cache = Path(cache)
    cache.mkdir(parents=True, exist_ok=True)
    for name, (repo, commit, digest) in PINS.items():
        target = cache / (name + ".zip")
        if target.exists():
            verify(target.read_bytes(), digest, name)
            continue
        url = f"https://codeload.github.com/commerceguys/{repo}/zip/{commit}"
        with urlopen(url, timeout=60) as response:
            raw = response.read(8 << 20)
        verify(raw, digest, name)
        with target.open("xb") as output:
            output.write(raw)


def resources(cache, scale):
    if scale == "small":
        return {}
    if scale != "moderate":
        raise ValueError("unknown retail scale")
    data = {}
    for name, (repo, commit, digest) in PINS.items():
        raw = verify((Path(cache) / (name + ".zip")).read_bytes(), digest, name)
        with ZipFile(io.BytesIO(raw)) as archive:
            prefix = f"{repo}-{commit}/"
            data["internal/tables/LICENSE-" + name] = archive.read(prefix + "LICENSE")
            for path in archive.namelist():
                match = re.fullmatch(
                    prefix
                    + r"resources/((?:country|subdivision|currency|language)/[a-zA-Z0-9_-]+\.json)",
                    path,
                )
                if match:
                    dest = "internal/tables/" + match[1]
                    if dest in data:
                        raise ValueError("duplicate table " + dest)
                    data[dest] = archive.read(path)
    if len(data) != 1267:
        raise ValueError("incomplete directory")
    return data


def render(cache, scale, arm):
    if scale not in SCALES or arm not in ARMS:
        raise ValueError("unknown retail application")
    root = ROOT / scale / arm
    files = {}
    for path in sorted(root.rglob("*")):
        if path.is_symlink() or not path.resolve().is_relative_to(root):
            raise ValueError("linked source " + str(path))
        if path.is_file():
            key = path.relative_to(root).as_posix()
            if path.suffix != ".go" and key not in {"go.mod", "README.md"}:
                raise ValueError("unexpected source " + key)
            files[key] = path.read_bytes()
    if not {"main.go", "go.mod", "README.md"} <= files.keys():
        raise ValueError("incomplete retail application")
    return files | resources(cache, scale)


def export(cache, scale, arm, dest):
    files = render(cache, scale, arm)
    dest = Path(dest)
    dest.mkdir(parents=True, exist_ok=False)
    for name, raw in files.items():
        path = dest / name
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("xb") as f:
            f.write(raw)
    return dest


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(required=True)
    fetch = commands.add_parser("acquire")
    fetch.add_argument("cache", type=Path)
    fetch.set_defaults(run=acquire)
    app = commands.add_parser("export")
    app.add_argument("cache", type=Path)
    app.add_argument("scale", choices=SCALES)
    app.add_argument("arm", choices=ARMS)
    app.add_argument("dest", type=Path)
    app.set_defaults(run=export)
    args = vars(parser.parse_args())
    args.pop("run")(**args)
