"""Offline research products. Never uploads data or runs a model."""
import argparse
from datetime import datetime, timezone
from pathlib import Path

from campaigns.archive import Archive, canonical, fingerprint
from campaigns.history import report, verify_seal
from campaigns.plans import requalify, inspect_plan


def product(store, sealed):
    data = report(store,sealed)
    record,definition,_ = verify_seal(store,sealed)
    plan,_ = inspect_plan(store,record['plan'])
    data.update(schema='website/1', registered=plan['created'],
                series=fingerprint([definition['kind'],definition['common']]),
                common=definition['common'],
                profiles={p:fingerprint(refs) for p,refs in definition['profiles'].items()},
                tasks={t:fingerprint(refs) for t,refs in definition['tasks'].items()},
                units={'_ms':'milliseconds','_nusd':'nanodollars','completion':'fraction',
                       'first_completion':'fraction','wilson95':'fraction','_bytes':'bytes'},
                status='withdrawn' if data['correction'] else
                       ('incomplete' if not data['complete'] else definition['kind']))
    if data['correction']:
        note=store.load(data['correction'],'correction/1')
        data['successor']=note['successor']
    return data


def export(store, sealed, destination):
    """Write an immutable local version. Release review and hosting are external."""
    data = product(store,sealed)
    encoded = canonical(data)
    version = fingerprint(data)
    path = Path(destination).resolve()
    if path.is_relative_to(store.root) or store.root.is_relative_to(path):
        raise ValueError('export directory must be separate from evidence')
    artifact = path/'v1'/version/'report.json'
    store.install(artifact,encoded)
    return artifact


def eligible(store, sealed, target_plan, continuity, at=None):
    """Evaluate existing cells against a future registration, never infer drift from a name."""
    _, previous, rows = verify_seal(store,sealed)
    target, requested = inspect_plan(store,target_plan)
    drift = store.load(continuity,'continuity/1')
    if drift['baseline']!=sealed or drift['target']!=target_plan:
        raise ValueError('wrong continuity scope')
    for field in ('identity','sentinels','controls','exposure_review'):
        if not store.read(drift[field]):
            raise ValueError('empty review evidence')
    if not drift['reviewer'] or type(drift['verified']) is not bool:
        raise ValueError('invalid continuity review')
    now = at or datetime.now(timezone.utc)
    start = datetime.fromisoformat(drift['reviewed'])
    end = datetime.fromisoformat(drift['expires'])
    if not datetime.fromisoformat(target['created'])<=start<=now<end:
        raise ValueError('stale or future continuity review')
    if set(drift['exposed'])-set(requested['tasks']):
        raise ValueError('unknown exposure review scope')
    status = 'verified' if drift['verified'] else 'unknown'
    # Include historical arms absent from a selective target. They may serve as
    # controls only where the same task and common conditions survive.
    expanded = dict(requested, profiles=dict(requested['profiles']), bindings=dict(requested['bindings']))
    for profile in previous['profiles'].keys()-requested['profiles'].keys():
        expanded['profiles'][profile]=previous['profiles'][profile]
        expanded['bindings'][profile]=previous['bindings'][profile]
    matrix = requalify(previous, expanded, model_status=status, exposed=drift['exposed'])
    data=report(store,sealed)
    for item in matrix:
        matches = [r for r in rows if (r['profile'],r['task'])==(item['profile'],item['task'])]
        if data['correction']:
            item['reasons'].append('withdrawn')
        if sum(r['valid'] for r in matches)!=previous['limits']['repetitions']:
            item['reasons'].append('incomplete')
        if any(r['outcome'] in ('invalid_task','isolation') for r in matches):
            item['reasons'].append('integrity_incident')
        item['reuse']=not item['reasons']
        item['baseline_cell']=matches[0]['cell'] if item['reuse'] else None
    return dict(schema='eligibility/1', baseline=sealed, target=target_plan, continuity=continuity,
                evaluated=now.isoformat(), cells=matrix)


def comparison(store, left, right, continuity):
    """Report comparable changes only, retaining identities for both populations."""
    a, b = product(store,left), product(store,right)
    if left==right or a['plan']==b['plan']:
        raise ValueError('distinct populations required')
    def requests(data):
        keys=set()
        for row in data['rows']:
            ref=store.load(row['evidence'],'receipt/1')['observation']
            observation=store.load(ref,'observation/1')
            keys.update(r['request'] for r in observation['requests'])
        return keys
    if requests(a) & requests(b):
        raise ValueError('campaigns share model invocations')
    eligibility = eligible(store,left,b['plan'],continuity)
    if b['correction'] or not b['complete']:
        raise ValueError('invalid target')
    if a['series']!=b['series']:
        raise ValueError('incompatible series')
    pairs=[]
    # An unchanged control may be compared to a new profile. Never authorize a
    # comparison when the common task identity or population is incompatible.
    for check in eligibility['cells']:
        if not check['reuse']:
            continue
        task=check['task']
        baseline=next(c for c in a['cells'] if c['cell']==check['baseline_cell'])
        for profile in sorted(b['profiles']):
            sample=[r for r in b['rows'] if r['profile']==profile and r['task']==task]
            if not sample or any(r['outcome'] in ('invalid_task','isolation') for r in sample):
                continue
            current=next(c for c in b['cells'] if c['cell']==sample[0]['cell'])
            measures={}
            for key in ('completion','first_completion','per_success_nusd'):
                old,new=baseline[key],current[key]
                measures[key]=dict(before=old,after=new,
                                   delta=new-old if old is not None and new is not None else None,
                                   relative=(new-old)/old if old and new is not None else None)
            pairs.append(dict(task=task,baseline=check['profile'],target=profile,
                              baseline_cell=baseline['cell'],target_cell=current['cell'],
                              measures=measures))
    if not pairs:
        raise ValueError('no comparable populations')
    return dict(schema='comparison/1',before=left,after=right,eligibility=eligibility,pairs=pairs)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    parser.add_argument('seal')
    action=parser.add_mutually_exclusive_group(required=True)
    action.add_argument('--export', type=Path)
    action.add_argument('--verify', action='store_true')
    action.add_argument('--eligible', nargs=2, metavar=('PLAN','REVIEW'))
    action.add_argument('--compare', nargs=2, metavar=('SEAL','REVIEW'))
    args=parser.parse_args()
    if not args.archive.is_dir():
        parser.error('archive must already exist')
    db=Archive(args.archive)
    if args.export:
        print(export(db,args.seal,args.export))
    elif args.verify:
        print(fingerprint(product(db,args.seal)))
    elif args.eligible:
        print(canonical(eligible(db,args.seal,*args.eligible)).decode())
    else:
        print(canonical(comparison(db,args.seal,*args.compare)).decode())
