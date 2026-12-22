"""Restore immutable source trees without checking out or updating a branch."""

from pathlib import Path
import hashlib
import subprocess
import json
import argparse

from campaigns.archive import identity, check_id, canonical

ROOT = Path(__file__).resolve().parents[1]


def git(*args, data=None):
    return subprocess.run(
        ["git", "--no-replace-objects", *args],
        cwd=ROOT,
        input=data,
        check=True,
        stdout=subprocess.PIPE,
    ).stdout


def source(revision, dest):
    """Materialize tracked bytes only. No user checkout filters, executable hooks or symlinks."""
    if len(revision) != 40 or any(c not in "0123456789abcdef" for c in revision):
        raise ValueError("full historical commit required")
    git("merge-base", "--is-ancestor", revision, "HEAD")
    tree = git("rev-parse", revision + "^{tree}").strip().decode()
    names = {}
    for item in git("ls-tree", "-rz", revision).split(b"\0"):
        if not item:
            continue
        data, path = item.split(b"\t", 1)
        mode, kind, oid = data.decode().split()
        if mode not in ("100644", "100755") or kind != "blob":
            raise ValueError("non-regular content")
        key = path.decode()
        target = Path(key)
        if (
            target.is_absolute()
            or target.drive
            or ":" in key
            or "\\" in key
            or any(
                v.lower() == ".git" or v in ("", ".", "..") or v.endswith((" ", "."))
                for v in key.split("/")
            )
        ):
            raise ValueError("unsafe git entry")
        names[key] = oid
    if len(set(k.casefold() for k in names)) != len(names):
        raise ValueError("path collision")
    dest.mkdir(parents=True, exist_ok=False)
    payload = git(
        "cat-file", "--batch", data="".join(v + "\n" for v in names.values()).encode()
    )
    start = 0
    files = {}
    for name, oid in names.items():
        split = payload.index(b"\n", start)
        key, kind, size = payload[start:split].decode().split()
        start = split + 1
        end = start + int(size)
        data = payload[start:end]
        if (
            key != oid
            or kind != "blob"
            or payload[end : end + 1] != b"\n"
            or hashlib.sha1(
                b"blob " + size.encode() + b"\0" + data, usedforsecurity=False
            ).hexdigest()
            != oid
        ):
            raise ValueError("git object disagreement")
        start = end + 1
        path = dest / name
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("xb") as f:
            f.write(data)
        files[name] = identity(data)
        if identity(path.read_bytes()) != files[name]:
            raise ValueError("restore mismatch")
    if start != len(payload):
        raise ValueError("unexpected objects")
    return dict(commit=revision, tree=tree, files=files)


def verify(primary, replica):
    """Verify identical object and reference sets against content addresses."""
    roots = [Path(x).resolve(strict=True) for x in (primary, replica)]
    if roots[0] == roots[1]:
        raise ValueError("same copy")

    def keys(root):
        for path in root.rglob("*"):
            if path.is_symlink() or not path.resolve().is_relative_to(root):
                raise ValueError("linked entry")
            if path.is_file():
                yield path.relative_to(root).as_posix()

    keys_a = set(keys(roots[0]))
    if not keys_a or keys_a != set(keys(roots[1])):
        raise ValueError("missing evidence")
    manifest = {}
    size = 0
    for key in sorted(keys_a):
        raw = (roots[0] / key).read_bytes()
        if raw != (roots[1] / key).read_bytes():
            raise ValueError("copy mismatch")
        digest = identity(raw)
        if (
            key.startswith("objects/")
            and key != "objects/" + digest[:2] + "/" + digest[2:]
        ):
            raise ValueError("bad address")
        if key.startswith("refs/"):
            pointer = check_id(raw.decode().strip())
            if "objects/" + pointer[:2] + "/" + pointer[2:] not in keys_a:
                raise ValueError("dangling pointer")
        size += len(raw)
        manifest[key] = digest
    return dict(entries=len(manifest), bytes=size, sha256=identity(canonical(manifest)))


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("revision")
    p.add_argument("destination", type=Path)
    args = p.parse_args()
    print(json.dumps(source(args.revision, args.destination), sort_keys=True))
