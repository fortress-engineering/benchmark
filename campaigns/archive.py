"""Local content-addressed research archive. Never mounted into an agent worker."""
import hashlib
from threading import RLock, get_ident
import json
import os
import re
import tempfile
import ntpath
from pathlib import Path, PurePosixPath


def canonical(data):
    return json.dumps(data, allow_nan=False, ensure_ascii=False, sort_keys=True,
                      separators=(',', ':')).encode()


def identity(data):
    return hashlib.sha256(data).hexdigest()


def fingerprint(data):
    return identity(canonical(data))


def check_id(value):
    if not isinstance(value, str) or not re.fullmatch('[0-9a-f]{64}', value):
        raise ValueError('invalid object identity')
    return value


class Archive:
    """Install complete objects by hard link, refusing replacement even under races."""
    _window = None

    def window(self):
        current = self._window
        if current is not None and current.owner != get_ident():
            raise ValueError("concurrent archive use")
        return current

    def __init__(self, root):
        self._lease_lock = RLock()
        self.root = Path(root).resolve()
        self.root.mkdir(parents=True, exist_ok=True)

    def path(self, key):
        check_id(key)
        return self.root / 'objects' / key[:2] / key[2:]

    def confined(self, path):
        # Never follow a redirected object prefix or a redirected withdrawal pin.
        for component in (path, *path.parents):
            if component == self.root:
                return path
            if component.is_symlink() or component.is_junction():
                raise ValueError('linked archive entry')
        raise ValueError('outside archive')

    def install(self, path, data):
        if self.window() is not None:
            raise ValueError("write during verification")
        self.confined(path)
        # Existing blobs remain immutable. Check actual bytes on every
        # volume without creating and flushing another copy of each one.
        if path.exists() or path.is_symlink():
            if (path.is_symlink() or not path.resolve().is_relative_to(self.root)
                    or path.read_bytes() != data):
                raise ValueError('refusing to replace immutable object')
            return
        path.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as temp:
            try:
                temp.write(data)
                temp.flush()
                os.fsync(temp.fileno())
            except BaseException:
                temp.close()
                Path(temp.name).unlink(missing_ok=True)
                raise
        try:
            try:
                os.link(temp.name, path)
            except FileExistsError:
                if path.is_symlink() or path.read_bytes() != data:
                    raise ValueError('refusing to replace immutable object')
            if os.name == 'posix':
                fd = os.open(path.parent, os.O_RDONLY)
                try:
                    os.fsync(fd)
                finally:
                    os.close(fd)
        finally:
            Path(temp.name).unlink(missing_ok=True)

    def put(self, data):
        key = identity(data)
        self.install(self.path(key), data)
        return key

    def read(self, key):
        window = self.window()
        if window is not None:
            check_id(key)
            if key in window.blobs:
                window.blobs.move_to_end(key)
                return window.blobs[key]
            path = self.path(key)
            # Eviction releases bytes, never the original read lease.
            data = (self.confined(path).read_bytes() if key in window.sizes
                    else window.guard.read(path))
            if identity(data) != key:
                raise ValueError("content mismatch: " + key)
            window.sizes[key] = len(data)
            if len(data) <= window.limit:
                while window.buffered + len(data) > window.limit:
                    window.buffered -= len(window.blobs.popitem(last=False)[1])
                window.buffered += len(data)
                window.blobs[key] = data
            return data
        path = self.confined(self.path(key))
        if path.is_symlink() or not path.resolve().is_relative_to(self.root):
            raise ValueError('invalid archive path')
        data = path.read_bytes()
        if identity(data) != key:
            raise ValueError('content mismatch: '+key)
        return data

    def save(self, record):
        return self.put(canonical(record))

    def load(self, key, schema):
        data = self.read(key)
        record = json.loads(data)
        if canonical(record) != data or record.get('schema') != schema:
            raise ValueError('wrong schema or noncanonical record')
        return record

    def pin(self, namespace, slot, key):
        self.read(key)
        if namespace not in ('plan', 'registration', 'start', 'receipt', 'seal', 'correction'):
            raise ValueError('unknown namespace')
        self.install(self.root/'refs'/namespace/check_id(slot), key.encode())

    def lookup(self, namespace, slot):
        if namespace not in ('plan', 'registration', 'start', 'receipt', 'seal', 'correction'):
            raise ValueError('unknown namespace')
        path = self.root/'refs'/namespace/check_id(slot)
        window = self.window()
        if window is not None:
            if path not in window.pins:
                window.pins[path] = check_id(window.guard.read(path).decode("ascii"))
            return window.pins[path]
        return check_id(self.confined(path).read_text(encoding='ascii'))

    def capture(self, directory):
        root = Path(directory).resolve(strict=True)
        if self.root.is_relative_to(root) or root.is_relative_to(self.root):
            raise ValueError('archive and source must be disjoint')
        files = {}
        for path in sorted(root.rglob('*')):
            name = path.relative_to(root).as_posix()
            if path.is_symlink() or path.is_junction() or '.git' in name.split('/'):
                raise ValueError('require a clean source export without VCS history or links')
            if path.is_dir():
                continue
            if not path.is_file():
                raise ValueError('special file in snapshot')
            files[name] = self.put(path.read_bytes())
        key = self.save(dict(schema='snapshot/1', files=files))
        self.snapshot(key)
        return key

    def snapshot(self, key, destination=None):
        window = self.window()
        if window is not None:
            check_id(key)
            if destination is not None:
                raise ValueError("export during verification")
            if key in window.manifests:
                return window.manifests[key].copy()
        files = self.load(key, 'snapshot/1')['files']
        if not files or len(set(p.casefold() for p in files)) != len(files):
            raise ValueError('empty or colliding snapshot')
        if destination is not None:
            dest = Path(destination).resolve()
            if dest.is_relative_to(self.root):
                raise ValueError('cannot materialize into archive')
            dest.mkdir(parents=True, exist_ok=False)
        for name, digest in files.items():
            if window is not None and name in window.names:
                if check_id(digest) not in window.sizes:
                    self.read(digest)
                continue
            path = PurePosixPath(name)
            if (not path.parts or path.as_posix()!=name or path.is_absolute()
                    or any(p in ('.','..') or p.lower()=='.git' or p.endswith(('.', ' '))
                           or ':' in p or '\\' in p or ntpath.isreserved(p)
                           for p in path.parts)):
                raise ValueError('unsafe snapshot member')
            if window is not None:
                window.names.add(name)
            blob = self.read(digest)
            if destination is not None:
                target = dest.joinpath(*path.parts)
                target.parent.mkdir(parents=True, exist_ok=True)
                with target.open('xb') as handle:
                    handle.write(blob)
        if window is not None:
            if len(window.manifests) >= 64:
                window.manifests.popitem(last=False)
            window.manifests[key] = files.copy()
        return files
