"""Disposable Linux worker for synthetic Go qualification."""
import subprocess
import uuid
from pathlib import Path

IMAGE = "golang@sha256:699337d620559a59b4a2bb298ad59611e535d2ee755a34cf2d2a98f37578dc80"


def worker(source: Path, command: list[str], data="", timeout=120):
    name = "qualification-" + uuid.uuid4().hex
    args = ["docker", "run", "--rm", "-i", "--name", name, "--pull=never",
            "--network=none", "--read-only", "--cap-drop=ALL", "--user=65534:65534",
            "--security-opt=no-new-privileges", "--memory=2g", "--cpus=2",
            "--pids-limit=256", "--tmpfs=/tmp:rw,exec,size=1g,mode=1777",
            "--mount", f"type=bind,src={source.resolve()},dst=/src,readonly", "-w", "/src",
            "-e", "HOME=/tmp", "-e", "GOPROXY=off", "-e", "GOTOOLCHAIN=local",
            IMAGE, *command]
    try:
        return subprocess.run(args, input=data, text=True, capture_output=True,
                              timeout=timeout, check=True).stdout
    except subprocess.TimeoutExpired:
        subprocess.run(["docker", "rm", "-f", name], capture_output=True, timeout=20)
        raise

