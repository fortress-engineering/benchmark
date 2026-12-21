"""Versioned architectural decisions from independently reviewed observations."""
from collections import Counter
from itertools import combinations
from math import comb, log2
from statistics import median


def fraction(n, d):
    return n / d if d else None


def decisions(values, choices):
    """None denotes an unclassified observation. Choices=None is an open domain."""
    counts = Counter(v for v in values if v is not None)
    if choices is not None:
        if len(set(choices)) != len(choices) or not choices or set(counts)-set(choices):
            raise ValueError('unregistered or duplicate choice')
    n = sum(counts.values())
    bits = sum((c/n)*log2(n/c) for c in counts.values()) if n >= 2 else None
    normalized = bits/log2(len(choices)) if bits is not None and choices and len(choices)>1 else None
    pairs = comb(n, 2)
    return dict(counts=dict(sorted(counts.items())), eligible=n, missing=len(values)-n,
                entropy_bits=bits, normalized=normalized, pairs=pairs,
                agreement=fraction(sum(comb(c, 2) for c in counts.values()), pairs))


def semantic(record):
    """Many physical locations may map to the same preregistered semantic value."""
    if record is None:
        return None
    if not record.get('evidence') or not record.get('reviewer') or not record.get('raw'):
        raise ValueError('unsubstantiated decision')
    return record['value']


def convergence(runs, catalog):
    if not runs or not catalog or len({r['id'] for r in runs}) != len(runs):
        raise ValueError('require distinct runs and a catalog')
    if len({r['cell'] for r in runs}) != 1:
        raise ValueError('cannot pool different cells')
    rows = {}
    for stage in ('first', 'final'):
        for group in ('all', 'accepted', 'adherent_accepted'):
            cohort = {}
            missing = []
            for r in runs:
                snapshot = r[stage]
                if snapshot is None:
                    missing.append(r['id'])
                    continue
                if type(snapshot['accepted']) is not bool or type(snapshot['adherent']) is not bool:
                    raise ValueError('missing adjudication')
                if group != 'all' and not snapshot['accepted']:
                    continue
                if group == 'adherent_accepted' and not snapshot['adherent']:
                    continue
                if set(snapshot['decisions']) != set(catalog):
                    raise ValueError('explicitly flag absent decisions')
                cohort[r['id']] = snapshot

            by_decision = {}
            for key, domain in catalog.items():
                observations = [semantic(s['decisions'][key]) for s in cohort.values()]
                by_decision[key] = decisions(observations, domain)
            # Aligned directed edges use [semantic source, relationship, semantic target].
            pairs = []
            for a, b in combinations(sorted(cohort), 2):
                if any(cohort[k]['edges'] is None for k in (a,b)):
                    continue
                left, right = (set(map(tuple, cohort[k]['edges'])) for k in (a, b))
                if any(len(edge) != 3 for edge in left | right):
                    raise ValueError('untyped relationship')
                pairs.append(dict(ids=[a,b], added=sorted(right-left), removed=sorted(left-right),
                                  jaccard=fraction(len(left & right), len(left | right))))
            scores = [p['jaccard'] for p in pairs if p['jaccard'] is not None]
            rows[stage+'/'+group] = dict(population=len(runs), missing_snapshots=missing,
                                         included=sorted(cohort), decisions=by_decision, pairs=pairs,
                                         median_jaccard=median(scores) if scores else None)
    return dict(schema='convergence/1', cell=runs[0]['cell'], groups=rows)


def review(claims, relationships, documents, mutants):
    """Reviewed, bounded observations. Preserve input sheets in private evidence."""
    for sheet in (claims, documents, mutants):
        if len(set(row['id'] for row in sheet)) != len(sheet):
            raise ValueError('duplicate observation')
        for row in sheet:
            if not row.get('evidence') or not row.get('reviewer'):
                raise ValueError('missing provenance')
    owners = {}
    duties = Counter()
    for claim in claims:
        unique = set(claim['owners'])
        if len(unique) != len(claim['owners']):
            raise ValueError('duplicate authority')
        duties.update(unique)
        owners[claim['id']] = unique
    aligned = [(owners[a], owners[b]) for a,b in set(map(tuple,relationships))]
    classified = [(a,b) for a,b in aligned if len(a)==len(b)==1]
    # Cohesion is the fraction of within-owner pairs related in either direction.
    undirected = {frozenset([a,b]) for a,b in relationships if a != b}
    same = [frozenset([a,b]) for a,b in combinations(owners,2)
            if len(owners[a])==1 and owners[a]==owners[b]]
    for doc in documents:
        if doc['status'] not in ('accurate','stale','unknown'):
            raise ValueError('invalid claim status')
    outcomes = Counter(m['status'] for m in mutants)
    if set(outcomes)-{'killed','survived','equivalent','invalid','unresolved'}:
        raise ValueError('invalid mutant disposition')
    assessed = sum(d['status'] != 'unknown' for d in documents)
    return dict(schema='review/1', responsibilities=len(owners), distribution=dict(duties),
                orphaned=sorted(k for k,v in owners.items() if not v),
                competing=sorted(k for k,v in owners.items() if len(v)>1),
                relationship_count=len(aligned), classified=len(classified),
                cross_owner=fraction(sum(a!=b for a,b in classified),len(classified)),
                cohesion=fraction(sum(pair in undirected for pair in same),len(same)),
                within_pairs=len(same),
                doc_coverage=fraction(sum(bool(c['references']) for c in claims),len(claims)),
                doc_assessed=assessed, doc_total=len(documents),
                doc_accuracy=fraction(sum(d['status']=='accurate' for d in documents), assessed),
                mutations=dict(outcomes),
                kill_rate=fraction(outcomes['killed'],outcomes['killed']+outcomes['survived']))
