"""Private offline custody. Retain the returned archive pin separately."""

from hashlib import sha256
from pathlib import PurePosixPath, PureWindowsPath
from zipfile import ZipFile, ZIP_DEFLATED
import json
from .build import check, digest


def valid(name):
    p = PurePosixPath(name)
    check(
        name
        and name == p.as_posix()
        and name not in (".", "manifest.json")
        and not p.is_absolute()
        and not PureWindowsPath(name).anchor
        and not set("\\:") & set(name)
        and not any(x.endswith((" ", ".")) for x in p.parts),
        name,
    )


def pack(paths, target):
    entries = {}
    keys = set()
    with ZipFile(target, "x", compression=ZIP_DEFLATED) as z:
        for key, path in sorted(paths.items()):
            valid(key)
            check(
                key.casefold() not in keys and not path.is_symlink() and path.is_file(),
                key,
            )
            keys.add(key.casefold())
            data = path.read_bytes()
            entries[key] = sha256(data).hexdigest()
            z.writestr(key, data)
        check(entries, "empty evidence")
        z.writestr("manifest.json", json.dumps(entries, sort_keys=True))
    return digest(target)


def restore(archive, pin, dest):
    check(digest(archive) == pin, "archive identity")
    dest.mkdir(parents=True)
    with ZipFile(archive) as z:
        entries = json.loads(z.read("manifest.json"))
        check(
            entries and sorted(z.namelist()) == sorted([*entries, "manifest.json"]),
            "coverage",
        )
        for name, expected in entries.items():
            valid(name)
            p = dest / name
            data = z.read(name)
            check(sha256(data).hexdigest() == expected, "entry digest")
            p.parent.mkdir(parents=True, exist_ok=True)
            with p.open("xb") as f:
                f.write(data)
    verify(dest, entries)
    return entries


def verify(dest, entries):
    check(
        {
            p.relative_to(dest).as_posix(): digest(p)
            for p in dest.rglob("*")
            if p.is_file()
        }
        == entries,
        "restoration",
    )
