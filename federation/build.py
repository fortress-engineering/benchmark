"""Export a group installation with its own network and retail modules."""

from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import sys

from commerce.build import ARMS, build, check, inventory, project as network


ROOT = Path(__file__).resolve().parent


def project(arm, dest, cache=None):
    retained = network(arm, dest, cache)
    for base, target in [
        (ROOT / arm, dest / "network/group"),
        (ROOT / "host", dest / "network"),
    ]:
        check(base.is_dir(), "missing group")
        for p in sorted(base.rglob("*")):
            check(not p.is_symlink(), "linked source")
            if p.is_file():
                check(p.suffix == ".go", p)
                q = target / p.relative_to(base)
                q.parent.mkdir(parents=True, exist_ok=True)
                with q.open("xb") as f:
                    f.write(p.read_bytes())
    files = inventory(dest)
    check(all(files[k] == v for k, v in retained.items()), "overlap")
    return files


if __name__ == "__main__":
    dest = Path(sys.argv[1]).absolute()
    dest.mkdir(parents=True)
    cache = Path(sys.argv[2]).absolute() if len(sys.argv) > 2 else None
    with ThreadPoolExecutor(2) as pool:
        list(
            pool.map(lambda arm: build(arm, dest, cache, project), sys.argv[3:] or ARMS)
        )
