"""Read-only validation leases for a local Windows archive."""

import os
import stat
from contextlib import ExitStack
from pathlib import Path

if os.name == "nt":
    import _winapi as win
    import ctypes
    from ctypes.wintypes import BOOL, DWORD, HANDLE, LPCWSTR, LPVOID

    _kernel = ctypes.WinDLL("kernel32", use_last_error=True)
    _info = _kernel.GetFileInformationByHandleEx
    _info.argtypes = HANDLE, ctypes.c_int, LPVOID, DWORD
    _info.restype = BOOL
    _watch = _kernel.FindFirstChangeNotificationW
    _watch.argtypes = LPCWSTR, BOOL, DWORD
    _watch.restype = HANDLE
    _unwatch = _kernel.FindCloseChangeNotification
    _unwatch.argtypes = (HANDLE,)
    _unwatch.restype = BOOL

    _SHARE_READ = 1
    _OPEN_REPARSE_POINT = 0x00200000
    _BACKUP_SEMANTICS = 0x02000000  # Permit opening directories.
    _ATTRIBUTE_TAG_INFO = 9
    # File name, directory name, attributes, size, last write. Omit last access.
    _CHANGES = 1 | 2 | 4 | 8 | 16


def _stop(notification):
    if not _unwatch(notification):
        raise ctypes.WinError(ctypes.get_last_error())


class Guard:
    """Hold read handles until the final subtree change check and scope exit."""

    def __init__(self, root: Path):
        self.root = Path(root).absolute()
        self._stack = None

    def __enter__(self):
        if os.name != "nt" or self._stack is not None:
            raise RuntimeError("requires an inactive Windows archive guard")
        self._directories = set()
        self._stack = ExitStack()
        try:
            self._hold(self.root, directory=True)
            if self.root.resolve(strict=True) != self.root:
                raise ValueError("require a resolved archive root")
            # NTFS may report a directory's earlier last write on first close.
            # Pin existing object shards and ref namespaces before monitoring,
            # without scanning the files or following redirected directories.
            for base in (self.root / "objects", self.root / "refs"):
                try:
                    self._hold(base, directory=True)
                except FileNotFoundError:
                    continue
                with os.scandir(base) as entries:
                    for entry in entries:
                        if entry.is_dir(follow_symlinks=False):
                            if os.path.isreserved(entry.name):
                                raise ValueError("invalid archive directory")
                            directory = Path(entry.path)
                            self._hold(directory, directory=True)
                            directory.lstat()  # Open and close while already pinned.
            self._notification = _watch(str(self.root), True, _CHANGES)
            if self._notification == win.INVALID_HANDLE_VALUE:
                raise ctypes.WinError(ctypes.get_last_error())
            self._stack.callback(_stop, self._notification)
            return self
        except BaseException:
            self._close()
            raise

    def _close(self):
        stack, self._stack = self._stack, None
        stack.close()

    def __exit__(self, kind, value, traceback):
        try:
            if kind is None:
                if win.WaitForSingleObject(self._notification, 0) != win.WAIT_TIMEOUT:
                    raise ValueError("archive changed during validation")
        finally:
            self._close()

    def _hold(self, path, *, directory):
        # Open parents first. Inspect the actual held entry without following
        # its final component, then keep denying write and delete sharing.
        handle = win.CreateFile(
            str(path), win.GENERIC_READ, _SHARE_READ, 0, win.OPEN_EXISTING,
            _OPEN_REPARSE_POINT | _BACKUP_SEMANTICS, 0,
        )
        self._stack.callback(win.CloseHandle, handle)
        info = (DWORD * 2)()  # FILE_ATTRIBUTE_TAG_INFO
        if not _info(handle, _ATTRIBUTE_TAG_INFO, info, ctypes.sizeof(info)):
            raise ctypes.WinError(ctypes.get_last_error())
        if (
            win.GetFileType(handle) != win.FILE_TYPE_DISK
            or info[0] & (stat.FILE_ATTRIBUTE_REPARSE_POINT | stat.FILE_ATTRIBUTE_DEVICE)
            or bool(info[0] & stat.FILE_ATTRIBUTE_DIRECTORY) != directory
        ):
            raise ValueError("linked or unexpected archive entry")
        if directory:
            self._directories.add(str(path))
        return handle

    def read(self, path: Path) -> bytes:
        if self._stack is None:
            raise RuntimeError("inactive archive guard")
        parts = path.relative_to(self.root).parts
        if (
            len(parts) < 2
            or parts[0] not in ("objects", "refs")
            or any(p == ".." or os.path.isreserved(p) for p in parts)
        ):
            raise ValueError("invalid archive path")
        parent = self.root
        for name in parts[:-1]:
            parent = parent / name
            if str(parent) not in self._directories:
                self._hold(parent, directory=True)
        handle = self._hold(parent / parts[-1], directory=False)
        # Native handles avoid the CRT descriptor limit on large archives.
        chunks = []
        while True:
            chunk, error = win.ReadFile(handle, 65536)
            if error:
                raise ctypes.WinError(error)
            if not chunk:
                return b"".join(chunks)
            chunks.append(chunk)
