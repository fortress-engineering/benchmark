"""Trusted transport, independent bank implementations and crash injector."""
import json
import os
import sqlite3
import subprocess
import threading
from pathlib import Path


def transact(path, verb, key, cents, fault):
    if fault in ("offline", "mismatch"):
        return fault
    if path.suffix == ".db":
        db = sqlite3.connect(path)
        try:
            with db:
                db.execute("CREATE TABLE IF NOT EXISTS payment (k TEXT PRIMARY KEY, amount INTEGER)")
                if verb == "send":
                    db.execute("INSERT OR IGNORE INTO payment VALUES (?,?)", (key, cents))
                row = db.execute("SELECT amount FROM payment WHERE k=?", (key,)).fetchone()
                value = row[0] if row else None
        finally:
            db.close()
    else:
        data = json.loads(path.read_bytes()) if path.exists() else {}
        if verb == "send" and key not in data:
            data[key] = cents
            tmp = path.with_suffix(".next")
            with tmp.open("w") as out:
                json.dump(data, out)
                out.flush()
                os.fsync(out.fileno())
            tmp.replace(path)
        value = data.get(key)
    if value is None:
        return "absent"
    if value != cents:
        return "mismatch"
    return fault or "confirmed"


class Driver:
    """One private working directory per serial merchant. No concurrent writers."""
    def __init__(self, exe, home, provider="json"):
        self.exe = Path(exe).resolve()
        self.home = Path(home)
        self.home.mkdir(parents=True, exist_ok=True)
        self.bank = self.home.parent / (self.home.name + "." + provider)
        self.proc = None
        self.lock = threading.Lock()
        self.log = []

    def stop(self):
        if self.proc:
            self.proc.stdin.close()
            code = self.proc.wait(timeout=10)
            self.proc.stdout.close()
            self.proc = None
            if code:
                raise RuntimeError(code)

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        self.stop()

    def step(self, c):
        with self.lock:
            if self.proc is None:
                self.proc = subprocess.Popen([self.exe], cwd=self.home,
                    stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
                    encoding="utf8", env={k:os.environ[k] for k in ("SystemRoot","WINDIR") if k in os.environ})
            p = self.proc
            command = dict(c)
            fault = command.pop("Fault", "")
            p.stdin.write(json.dumps(command)+"\n")
            p.stdin.flush()
            calls = []
            while True:
                line = p.stdout.readline()
                if not line:
                    code = p.wait(timeout=10)
                    p.stdin.close()
                    p.stdout.close()
                    self.proc = None
                    if code != {"before":71, "after":72}.get(c.get("Cut")):
                        raise RuntimeError(("unexpected exit", code))
                    result = None
                    break
                result = json.loads(line)
                if "Verb" not in result:
                    break
                if calls:
                    raise ValueError("repeated bank invocation")
                args = result["Verb"], result["Key"], result["Amount"]
                reply = transact(self.bank, *args, fault)
                calls.append((*args, reply))
                p.stdin.write(json.dumps(reply)+"\n")
                p.stdin.flush()
            item = result, next(iter(calls), None)
            self.log.append((c, item))
            return item
