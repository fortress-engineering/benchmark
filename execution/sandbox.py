"""Cold worker per native command. Never mount the archive or an editable host directory."""

import json
import os
import re
import subprocess
import tarfile
import io
from contextlib import contextmanager
import time
import uuid
from threading import Thread, Event

from execution.worker import IMAGE as BASE

# Only an immutable ID may opt into the separately audited standard-library image.
IMAGE = os.environ.get("BENCHMARK_TOOLCHAIN", BASE)
if IMAGE != BASE and not re.fullmatch(r"sha256:[0-9a-f]{64}", IMAGE):
    raise ValueError("immutable toolchain ID required")


class InfrastructureError(RuntimeError):
    pass


def docker(*args, timeout=30):
    p = subprocess.run(["docker", *args], capture_output=True, timeout=timeout)
    if p.returncode:
        raise InfrastructureError(p.stderr.decode(errors="replace")[:512])
    return p.stdout


def bounded(args, data, deadline, capacity):
    """Drain both pipes concurrently. Kill the CLI and dispose of worker on overflow."""
    limit = Event()
    buffers = [bytearray(), bytearray()]
    with subprocess.Popen(
        args, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE
    ) as proc:

        def feed():
            try:
                with proc.stdin:
                    proc.stdin.write(data)
            except BrokenPipeError:
                pass

        def drain(stream, buf):
            while chunk := stream.read1(16384):
                available = capacity - len(buf)
                buf.extend(chunk[:available])
                if len(chunk) > available:
                    limit.set()

        threads = [
            Thread(target=feed),
            Thread(target=drain, args=(proc.stdout, buffers[0])),
            Thread(target=drain, args=(proc.stderr, buffers[1])),
        ]
        for thread in threads:
            thread.start()
        reason = None
        while proc.poll() is None:
            if limit.wait(0.02) or time.monotonic() >= deadline:
                reason = "output_limit" if limit.is_set() else "timeout"
                proc.kill()
                break
        proc.wait()
        for thread in threads:
            thread.join()
        if limit.is_set():
            reason = "output_limit"
        return dict(
            exit=proc.returncode,
            reason=reason,
            stdout=buffers[0].decode(errors="replace"),
            stderr=buffers[1].decode(errors="replace"),
        )


METER = """
if test -r /sys/fs/cgroup/cpuacct/cpuacct.usage; then
  cat /sys/fs/cgroup/cpuacct/cpuacct.usage /sys/fs/cgroup/memory/memory.max_usage_in_bytes
else
  awk '$1=="usage_usec" {printf "%.0f\\n",$2*1000}' /sys/fs/cgroup/cpu.stat
  cat /sys/fs/cgroup/memory.peak
fi
"""


@contextmanager
def volume(store, source):
    """Transfer regular files into an anonymous volume via a stopped container."""
    files = store.snapshot(source)
    bundle = io.BytesIO()
    with tarfile.open(fileobj=bundle, mode="w") as tar:
        for name, digest in files.items():
            body = store.read(digest)
            entry = tarfile.TarInfo(name)
            entry.mode = 0o444
            entry.size = len(body)
            tar.addfile(entry, io.BytesIO(body))
    holder = (
        docker(
            "create",
            "--network=none",
            "--pull=never",
            "--read-only",
            "--cap-drop=ALL",
            "--user=65534:65534",
            "--volume=/src",
            IMAGE,
            "true",
        )
        .decode()
        .strip()
    )
    if not re.fullmatch("[0-9a-f]{64}", holder):
        raise InfrastructureError("invalid holder")
    try:
        supplied = subprocess.run(
            ["docker", "cp", "-", holder + ":/src"],
            input=bundle.getvalue(),
            timeout=60,
            capture_output=True,
        )
        if supplied.returncode:
            raise InfrastructureError(
                "volume import: " + supplied.stderr.decode(errors="replace")[:260]
            )
        yield holder
    finally:
        docker("rm", "-v", holder)


def execute(store, source, command, seconds, data=b"", capacity=131072):
    if seconds <= 0 or capacity <= 0:
        raise ValueError("positive worker budgets required")
    started = time.monotonic()
    name = "research-" + uuid.uuid4().hex
    with volume(store, source) as holder:
        try:
            docker(
                "run",
                "--detach",
                "--name",
                name,
                "--pull=never",
                "--network=none",
                "--cap-drop=ALL",
                "--security-opt=no-new-privileges",
                "--read-only",
                "--user=65534:65534",
                "--cpus=2",
                "--pids-limit=256",
                "--memory=2g",
                "--memory-swap=2g",
                "--tmpfs=/tmp:rw,exec,size=1g,mode=1777",
                "--volumes-from",
                holder + ":ro",
                "-w",
                "/src",
                "-e",
                "HOME=/tmp",
                "-e",
                "GOPROXY=off",
                "-e",
                "GOTOOLCHAIN=local",
                "-e",
                "GOCACHE=/tmp/go-build",
                "-e",
                "GOFLAGS=-mod=readonly",
                "-e",
                "GOMAXPROCS=2",
                IMAGE,
                "sleep",
                str(int(seconds) + 60),
            )
            info = json.loads(docker("inspect", name))[0]
            host = info["HostConfig"]
            if (
                host["NetworkMode"] != "none"
                or not host["ReadonlyRootfs"]
                or info["Config"]["User"] != "65534:65534"
                or host["NanoCpus"] != 2_000_000_000
                or host["Memory"] != 2**31
                or host["PidsLimit"] != 256
                or info["Config"]["Image"] != IMAGE
                or [
                    (m["Destination"], m["RW"])
                    for m in info["Mounts"]
                    if m["Type"] != "tmpfs"
                ]
                != [("/src", False)]
            ):
                raise InfrastructureError("worker isolation mismatch")
            if IMAGE != BASE:
                if info["Image"] != IMAGE:
                    raise InfrastructureError("worker image drift")
                docker("exec", name, "tar", "-C", "/tmp", "-xf", "/standard.tar")
            outcome = bounded(
                ["docker", "exec", "-i", name, *command],
                data,
                started + seconds,
                capacity,
            )
            # Separate trusted process reads worker totals, including its own overhead.
            if outcome["reason"] is None:
                cpu, peak = map(
                    int, docker("exec", name, "/bin/sh", "-ec", METER).split()
                )
                if (
                    outcome["exit"] in (125, 126, 127)
                    and "docker" in outcome["stderr"].lower()
                ):
                    raise InfrastructureError("worker invocation failed")
            else:
                cpu, peak = None, None
            outcome.update(
                source=source,
                image=info["Image"],
                container=info["Id"],
                command=command,
                cpu_ns=cpu,
                peak_bytes=peak,
            )
        finally:
            if docker("ps", "-aq", "--filter", f"name=^/{name}$").strip():
                docker("rm", "-f", name)
    outcome["wall_ms"] = round((time.monotonic() - started) * 1000)
    return outcome
