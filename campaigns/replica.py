"""Write each object and immutable pin to two independently backed volumes."""

from collections import OrderedDict
from contextlib import ExitStack, contextmanager
from functools import wraps
import os
from threading import get_ident
import shutil
import subprocess
from campaigns.archive import Archive


class Replicated(Archive):
    def __init__(self, primary, mirror):
        super().__init__(primary)
        self.replica = Archive(mirror)
        roots = [self.root, self.replica.root]
        disks = []
        for root in roots:
            letter = root.drive.rstrip(":")
            if len(letter) != 1 or not letter.isalpha():
                raise ValueError("require local disk")
            disk = subprocess.check_output(
                [
                    "pwsh",
                    "-NoProfile",
                    "-Command",
                    f"(Get-Partition -DriveLetter {letter}).DiskNumber",
                ],
                text=True,
            ).strip()
            if (
                not disk.isdigit()
                or disk in disks
                or shutil.disk_usage(root).free < 5 * 1024**3
            ):
                raise ValueError("require two disks with free space")
            disks.append(disk)

    def install(self, path, data):
        if self.window() is not None:
            raise ValueError("write during verification")
        target = self.replica.root / path.relative_to(self.root)
        self.replica.install(target, data)
        if target.read_bytes() != data:
            raise ValueError("replication failure")
        super().install(path, data)
        # Confirm both installed names after closing the temporary links.
        # On NTFS the first open can also publish a deferred write event.
        if path.read_bytes() != data:
            raise ValueError("primary verification failure")


class _Window:
    def __init__(self, guard):
        self.owner = get_ident()
        self.guard = guard
        self.blobs = OrderedDict()
        self.sizes = {}
        self.buffered = 0
        self.limit = 64 * 1024**2
        self.manifests = OrderedDict()
        self.names = set()
        self.no_corrections = False
        self.pins = {}
        self.active = set()
        self.trees = {}
        self.snapshots = set()


@contextmanager
def validation(db):
    """One read-only replay on stable, independent volumes. No shared sessions."""
    if os.name != "nt" or type(db) is not Replicated:
        yield
        return
    from campaigns.guard import Guard

    with ExitStack() as stack:
        stores = (db, db.replica)
        for store in stores:
            if not store._lease_lock.acquire(blocking=False):
                raise ValueError("concurrent verification")
            stack.callback(store._lease_lock.release)
        if db.window() is not None:
            if db.replica.window() is None:
                raise ValueError("unpaired verification")
            yield
            return
        if db.replica.window() is not None:
            raise ValueError("overlapping verification")
        guards = [stack.enter_context(Guard(store.root)) for store in stores]
        for store, guard in zip(stores, guards, strict=True):
            store._window = _Window(guard)
            stack.callback(setattr, store, "_window", None)
        yield


def validated(function):
    @wraps(function)
    def scoped(db, *args, **kwargs):
        with validation(db):
            return function(db, *args, **kwargs)

    return scoped
