"""Exercise native sharing, redirection checks and monitoring on disposable trees."""

import os
import stat
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from campaigns import guard
from campaigns.guard import Guard


@unittest.skipUnless(os.name == "nt", "Windows validation leases")
class GuardTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name).resolve()
        self.root = self.home / "store"
        self.obj = self.root / "objects" / "ab" / "payload"
        self.pin = self.root / "refs" / "seal" / "slot"
        for path in (self.obj, self.pin):
            path.parent.mkdir(parents=True)
            path.write_bytes(b"data")

    def test_stable_roots_and_repeated_reads(self):
        other = self.home / "copy"
        empty = other / "refs" / "seal" / "other"
        empty.parent.mkdir(parents=True)
        empty.write_bytes(b"")
        data = bytes(range(256)) * 1025
        self.obj.write_bytes(data)
        with Guard(self.root) as first, Guard(other) as second:
            self.assertEqual(first.read(self.obj), data)
            self.assertEqual(second.read(empty), b"")
            self.assertEqual(first.read(self.obj), data)
            self.assertEqual(first.read(self.pin), b"data")
        with self.assertRaises(RuntimeError):
            first.read(self.obj)
        self.obj.write_bytes(b"released")
        empty.unlink()

    def test_thousands_of_native_handles(self):
        entries = [self.obj.with_name(str(i)) for i in range(4096)]
        for path in entries:
            path.write_bytes(path.name.encode())
        with Guard(self.root) as reader:
            for path in entries:
                self.assertEqual(reader.read(path), path.name.encode())
            for path in entries[::999]:
                with self.assertRaises(PermissionError):
                    path.unlink()
        entries[0].unlink()

    def test_denies_writes_deletes_and_ancestor_renames(self):
        # Some volumes signal the monitor even for unsuccessful operations.
        # Exercise sharing during a validation aborted due to contention.
        with self.assertRaisesRegex(RuntimeError, "contention"), Guard(self.root) as reader:
            reader.read(self.obj)
            reader.read(self.pin)
            for path in (self.obj, self.pin):
                with self.assertRaises(PermissionError):
                    path.write_bytes(b"changed")
                with self.assertRaises(PermissionError):
                    path.unlink()
            for path in (
                self.obj.parent,
                self.pin.parent,
                self.root / "objects",
                self.root / "refs",
                self.root,
            ):
                with self.assertRaises(PermissionError):
                    path.rename(path.with_name("moved"))
            raise RuntimeError("contention")
        self.assertEqual(self.obj.read_bytes(), b"data")
        self.assertEqual(self.pin.read_bytes(), b"data")
        self.root.rename(self.home / "moved")

    def test_denies_writes_through_another_hard_link(self):
        alias = self.home / "alias"
        alias.hardlink_to(self.obj)
        with Guard(self.root) as reader:
            reader.read(self.obj)
            with self.assertRaises(PermissionError):
                alias.write_bytes(b"changed")
        self.assertEqual(self.obj.read_bytes(), b"data")

    def test_existing_writer_blocks_read(self):
        with self.obj.open("r+b"), self.assertRaises(PermissionError):
            with Guard(self.root) as reader:
                reader.read(self.obj)

    def test_changed_subtree_fails_even_when_restored(self):
        withdrawal = self.pin.with_name("withdrawal")
        folder = self.root / "new"

        def transient():
            withdrawal.write_bytes(b"withdrawn")
            withdrawal.unlink()

        for action in (
            transient,
            folder.mkdir,
            lambda: self.pin.write_bytes(b"edit"),
            lambda: self.pin.write_bytes(b"extended"),
            self.pin.unlink,
        ):
            with self.subTest(action=action), self.assertRaisesRegex(ValueError, "changed"):
                with Guard(self.root) as reader:
                    reader.read(self.obj)
                    action()
        self.obj.unlink()

    def test_attribute_change(self):
        try:
            with self.assertRaisesRegex(ValueError, "changed"):
                with Guard(self.root) as reader:
                    reader.read(self.obj)
                    self.pin.chmod(stat.S_IREAD)
        finally:
            self.pin.chmod(stat.S_IWRITE)

    def test_bogus_paths(self):
        for path in (
            self.home / "outside",
            self.root / "other" / "x",
            self.obj.parent / ".." / "file",
            self.obj.parent,
            self.obj.with_name("payload:stream"),
            self.obj / "child",
        ):
            with self.subTest(path=path), self.assertRaises(ValueError):
                with Guard(self.root) as reader:
                    reader.read(path)

    def test_junctions(self):
        root_link = self.home / "root-link"
        leaf = self.obj.with_name("leaf")
        shard = self.obj.parent.with_name("redirect")
        for link, target, root, path in (
            (root_link, self.root, root_link, root_link / "refs" / "seal" / "slot"),
            (leaf, self.pin.parent, self.root, leaf),
            (shard, self.pin.parent, self.root, shard / "slot"),
        ):
            guard.win.CreateJunction(str(target), str(link))
            try:
                with self.subTest(link=link), self.assertRaises(ValueError):
                    with Guard(root) as reader:
                        reader.read(path)
            finally:
                link.rmdir()

    def test_file_symlink(self):
        link = self.obj.with_name("link")
        try:
            link.symlink_to(self.pin)
        except OSError as exc:
            if exc.winerror == 1314:
                self.skipTest("file symlink privilege unavailable")
            raise
        with self.assertRaises(ValueError):
            with Guard(self.root) as reader:
                reader.read(link)

    def test_reparse_flag_on_otherwise_regular_file(self):
        def flagged(handle, kind, result, size):
            result[0] = stat.FILE_ATTRIBUTE_REPARSE_POINT
            return True

        with Guard(self.root) as reader, patch.object(guard, "_info", flagged):
            with self.assertRaises(ValueError):
                reader.read(self.obj)

    def test_exceptions_release_everything(self):
        with self.assertRaisesRegex(RuntimeError, "interrupted"):
            with Guard(self.root) as reader:
                reader.read(self.obj)
                reader.read(self.pin)
                raise RuntimeError("interrupted")
        self.obj.unlink()
        self.pin.unlink()
        self.root.rename(self.home / "moved")

    def test_monitor_and_cleanup_errors_propagate(self):
        with patch.object(guard, "_watch", return_value=guard.win.INVALID_HANDLE_VALUE):
            with self.assertRaises(OSError), Guard(self.root):
                self.fail("monitor was not established")
        with patch.object(guard.win, "WaitForSingleObject", side_effect=OSError):
            with self.assertRaises(OSError), Guard(self.root) as reader:
                reader.read(self.obj)
        close = guard._unwatch

        def report_failure(notification):
            close(notification)
            return False

        with patch.object(guard, "_unwatch", report_failure):
            with self.assertRaises(OSError), Guard(self.root) as reader:
                reader.read(self.obj)
        self.obj.unlink()
        self.root.rename(self.home / "moved")
