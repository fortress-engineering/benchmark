"""Independent outcome and change observations, v1."""
from collections import defaultdict
from pathlib import PurePosixPath


def changes(before, after):
    """Use exact content only. Do not guess moves among repeated blobs."""
    if before['schema'] != 'intrinsic/1' or after['schema'] != 'intrinsic/1':
        raise ValueError('incompatible inventory')
    a, b = before['inventory'], after['inventory']
    removed = set(a)-set(b)
    added = set(b)-set(a)
    modified = sorted(p for p in set(a)&set(b) if a[p]['sha256'] != b[p]['sha256'])

    def index(rows):
        entries = defaultdict(list)
        for key, record in rows.items():
            entries[record['sha256']].append(key)
        return entries

    old, new = index(a), index(b)
    moved = []
    for sha in sorted(old.keys() & new.keys()):
        if len(old[sha]) == len(new[sha]) == 1:
            src, dst = old[sha][0], new[sha][0]
            if src in removed and dst in added:
                moved.append([src, dst])
                removed.remove(src)
                added.remove(dst)
    touched = added | removed | set(modified) | {p for pair in moved for p in pair}
    dirs = {PurePosixPath(p).parent.as_posix() for p in touched}
    docs = sorted(p for p in touched if p.lower().endswith('.md'))
    left, right = (set(map(tuple, s['imports']['edges'])) for s in (before, after))
    return dict(schema='changes/1', added=sorted(added), deleted=sorted(removed),
                modified=modified, moved=moved, directories=sorted(dirs),
                changed_documents=docs, edges_added=sorted(right-left), edges_removed=sorted(left-right))


def evaluate(catalog, observations, development_nusd, elapsed_ms):
    """The controller supplies the frozen rubric, never the candidate."""
    if not catalog or catalog.keys() != observations.keys():
        raise ValueError('observation population mismatch')
    groups = {}
    accepted = True
    for key, rule in catalog.items():
        observed = observations[key]
        if not observed.get('evidence') or type(observed['pass']) is not bool:
            raise ValueError('judgment lacks evidence')
        if type(rule['required']) is not bool:
            raise ValueError('invalid requirement')
        if rule['required'] and not observed['pass']:
            accepted = False
        group = groups.setdefault(rule['category'], {'passed':[], 'failed':[]})
        group['passed' if observed['pass'] else 'failed'].append(key)
    if not any(r['required'] for r in catalog.values()):
        raise ValueError('no required criteria')
    for values in groups.values():
        count = len(values['passed'])
        size = count + len(values['failed'])
        values.update(total=size, accuracy=count/size,
                      cost_per_pass_nusd=development_nusd/count
                      if count and development_nusd is not None else None,
                      ms_per_pass=elapsed_ms/count if count else None)
    return dict(schema='outcomes/1', accepted=accepted, groups=groups)


def detection(expected, alerts):
    """Expected maps independent control IDs to true defect presence."""
    alerts = set(alerts)
    if not expected or alerts-set(expected) or any(type(x) is not bool for x in expected.values()):
        raise ValueError('invalid detection population')
    positives = {key for key, label in expected.items() if label}
    negatives = set(expected)-positives
    return dict(true_positive=sorted(positives & alerts), true_negative=sorted(negatives-alerts),
                escaped=sorted(positives-alerts), false_positive=sorted(negatives & alerts),
                false_negative_rate=len(positives-alerts)/len(positives) if positives else None,
                false_positive_rate=len(negatives & alerts)/len(negatives) if negatives else None)
