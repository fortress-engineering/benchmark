"""Intrinsic v1. Inventory an isolated immutable, single-module Go source tree."""
import argparse
import hashlib
import json
import re
import subprocess
from collections import Counter, defaultdict
from pathlib import Path, PurePosixPath
from statistics import median
from tempfile import TemporaryDirectory


def ratio(n, d):
    return n / d if d else None


def distribution(values):
    values = list(values)
    return dict(count=len(values), total=sum(values), minimum=min(values, default=None),
                maximum=max(values, default=None), median=median(values) if values else None)


def words(s):
    return re.findall(r'[^\W_]+', re.sub(r'([a-z])([A-Z])', r'\1 \2', s).casefold())


def naming(paths):
    """Use repository-relative paths and retain each observation for audit."""
    result = {}
    for path in paths:
        p = PurePosixPath(path)
        ancestors = set(words(p.parent.as_posix()))
        seen = set()
        redundant = 0
        for token in words(p.stem):
            if token in ancestors or token in seen:
                redundant += len(token)
            seen.add(token)
        result[path] = dict(depth=len(p.parts)-1, path_chars=len(path),
                            filename_chars=len(p.name), repeated_token_chars=redundant,
                            distinct_terms=len(seen), terms_per_char=ratio(len(seen), len(p.stem)))
    # A pair needs one ascent or descent for every unshared path component.
    # Each directory-tree edge separates k leaves from N-k others.
    counts = Counter()
    for path in result:
        parts = PurePosixPath(path).parts
        counts.update(parts[:i] for i in range(1, len(parts)+1))
    n = len(result)
    distance = sum(k*(n-k) for k in counts.values())
    return dict(files=result, mean_tree_distance=ratio(distance, n*(n-1)//2),
                **{field: distribution(row[field] for row in result.values())
                   for field in ('depth', 'path_chars', 'filename_chars', 'repeated_token_chars',
                                 'distinct_terms', 'terms_per_char')})


def graph(nodes, edges):
    nodes = set(nodes)
    links = set(map(tuple, edges))
    if any(a not in nodes or b not in nodes for a, b in links):
        raise ValueError('dependency outside graph')
    outgoing = {k: set() for k in sorted(nodes)}
    incoming = {k: set() for k in outgoing}
    for a, b in links:
        outgoing[a].add(b)
        incoming[b].add(a)

    def walk(start, adjacency):
        seen = {start}
        queue = [start]
        for current in queue:
            for target in adjacency[current] - seen:
                seen.add(target)
                queue.append(target)
        return seen

    reach = {k: walk(k, incoming) for k in outgoing}
    components = set()
    for k in outgoing:
        group = reach[k] & walk(k, outgoing)
        if len(group) > 1 or k in outgoing[k]:
            components.add(tuple(sorted(group)))
    return dict(edges=sorted(links), cycles=sorted(components),
                density=ratio(sum(a != b for a, b in links), len(nodes)*(len(nodes)-1)),
                nodes={k: dict(fan_in=len(incoming[k]), fan_out=len(outgoing[k]),
                               affected=sorted(reach[k]-{k}),
                               propagation=ratio(len(reach[k])-1, len(nodes)-1))
                       for k in outgoing})


def inspect_go(root, paths, parser):
    if not paths:
        return {}
    result = subprocess.run([str(parser.resolve())], cwd=root, input=json.dumps(paths), encoding="utf-8",
                            capture_output=True, check=True, timeout=60)
    info = json.loads(result.stdout)
    if set(info) != set(paths):
        raise ValueError('incomplete parsed file inventory')
    return info


def inspect_snapshot(root, parser):
    root = Path(root).resolve(strict=True)
    if not root.is_dir():
        raise ValueError('expected directory')
    records = {}
    blocks = defaultdict(list)
    paragraphs = defaultdict(list)
    for path in sorted(root.rglob('*')):
        key = path.relative_to(root).as_posix()
        if '.git' in PurePosixPath(key).parts:
            continue
        if path.is_symlink() or (hasattr(path, 'is_junction') and path.is_junction()):
            raise ValueError(f'links excluded: {key}')
        if path.is_dir():
            continue
        if not path.is_file():
            raise ValueError(f'unsupported input: {key}')
        raw = path.read_bytes()
        records[key] = dict(bytes=len(raw), sha256=hashlib.sha256(raw).hexdigest())
        if key.endswith('.go'):
            lines = [(i, ' '.join(line.split())) for i, line in enumerate(raw.decode().splitlines(), 1)
                     if line.strip() and not line.lstrip().startswith('//')]
            records[key]['nonblank_lines'] = len(lines)
            for start in range(len(lines)-5):
                chunk = tuple(v for _, v in lines[start:start+6])
                blocks[chunk].append([key, lines[start][0]])
        if key.lower().endswith('.md'):
            for index, para in enumerate(re.split(r'\n\s*\n', raw.decode().replace('\r\n', '\n'))):
                normalized = ' '.join(para.split())
                if len(normalized) >= 80:
                    paragraphs[normalized].append([key, index])
    if not records:
        raise ValueError('empty snapshot')
    go = inspect_go(root, [p for p in records if p.endswith('.go')], parser)
    if go:
        if [p for p in records if PurePosixPath(p).name == 'go.mod'] != ['go.mod']:
            raise ValueError('one root go.mod required')
        match = re.search(r'(?m)^module\s+([^\s"]+)', (root/'go.mod').read_text(encoding='utf-8'))
        if not match:
            raise ValueError('unrecognized Go module')
        module = match[1]
    packages = {}
    for path in go:
        if not path.endswith('_test.go'):
            parent = PurePosixPath(path).parent.as_posix()
            packages[module if parent == '.' else module+'/'+parent] = parent
    edges, external = set(), set()
    for path, info in go.items():
        if path.endswith('_test.go'):
            continue
        source = PurePosixPath(path).parent.as_posix()
        for dep in info['Imports']:
            if dep in packages:
                edges.add((source, packages[dep]))
            else:
                external.add(dep)
    production = [v for p, v in go.items() if not p.endswith('_test.go')]
    def overlap(groups):
        return dict(windows=sum(map(len, groups.values())),
                    surplus=sum(len(g)-1 for g in groups.values()),
                    duplicates=[g for g in groups.values() if len(g)>1])
    return dict(schema='intrinsic/1', inventory=records,
                storage_bytes=sum(v['bytes'] for v in records.values()),
                inventory_bytes=len(json.dumps(sorted(records), ensure_ascii=False,
                                               separators=(',', ':')).encode()),
                naming=naming(records), source=go, imports=graph(packages.values(), edges),
                nonlocal_imports=sorted(external), source_clones=overlap(blocks),
                documentation_clones=overlap(paragraphs),
                complexity=distribution(f['Complexity'] for v in production for f in v['Functions']),
                api_doc_coverage=ratio(sum(v['Documented'] for v in production),
                                       sum(v['Public'] for v in production)))


def compare(before, after):
    if before['schema'] != 'intrinsic/1' or after['schema'] != before['schema']:
        raise ValueError('incompatible revisions')
    def diff(a, b):
        return dict(before=a, after=b, delta=b-a, reduction=ratio(a-b, a))
    return dict(storage_bytes=diff(before['storage_bytes'], after['storage_bytes']),
                inventory_bytes=diff(before['inventory_bytes'], after['inventory_bytes']),
                **{k: diff(before['naming'][k]['total'], after['naming'][k]['total'])
                   for k in ('filename_chars', 'path_chars', 'depth', 'repeated_token_chars')})


if __name__ == '__main__':
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument('root', type=Path)
    cli.add_argument('--compare', type=Path)
    args = cli.parse_args()
    with TemporaryDirectory() as temp:
        tool = Path(temp)/'parse.exe'
        subprocess.run(['go', 'build', '-o', str(tool), '.'],
                       cwd=Path(__file__).resolve().parent/'go_inventory', check=True)
        data = inspect_snapshot(args.root, tool)
        if args.compare:
            newer = inspect_snapshot(args.compare, tool)
            data = dict(previous=data, current=newer, changes=compare(data, newer))
        print(json.dumps(data, sort_keys=True, allow_nan=False))
