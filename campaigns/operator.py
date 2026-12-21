"""Operator entry point. Preview and status never contact a provider."""
import argparse
import json
import os
import secrets
from pathlib import Path

from campaigns.archive import Archive, canonical
from campaigns.plans import inspect_plan, freeze, now
from campaigns.registration import preview, configure
from campaigns.scheduler import dispatch, admission, pending
from execution.provider import post
from suite.judge import Judge
from suite.pack import ROOT


def subset(definition,profiles,tasks):
    profiles=profiles or sorted(definition['profiles'])
    tasks=tasks or sorted(definition['tasks'])
    if definition['kind']!='competitor':
        if set(profiles)!=set(definition['profiles']) or set(tasks)!=set(definition['tasks']):
            raise ValueError('calibration cannot be abbreviated')
    return dict(definition,profiles={p:definition['profiles'][p] for p in profiles},
                tasks={t:definition['tasks'][t] for t in tasks},
                bindings={p:{t:definition['bindings'][p][t] for t in tasks} for p in profiles})


def manifest(store, phase):
    if phase=='competitor':
        return store.save(json.loads((ROOT/'suite/commitment.json').read_bytes()))
    return None


def operate(args):
    store=Archive(args.archive)
    if args.action in ('preview','register'):
        definition=subset(configure(store,args.phase,args.effort,args.private),
                          args.profiles,args.tasks)
        data=preview(store,definition)
        if args.action=='preview':
            return data
        review=json.loads(args.review.read_bytes()) if args.review else None
        admission(store,definition,review)
        key=freeze(store,definition,secrets.token_hex(32))
        store.pin('registration',key,store.save(dict(schema='registration/1',plan=key,
                  reviewed=now(),review=review,manifest=manifest(store,args.phase),definition=data['definition'])))
        return dict(**data,plan=key)

    plan,definition=inspect_plan(store,args.plan)
    if args.action=='status':
        outstanding=list(pending(store,args.plan,plan,definition))
        return dict(total=len(plan['slots']),pending=len(outstanding),
                    next_slot=outstanding[0] if outstanding else None)
    if definition['kind'] not in ('competitor','calibration') or args.authorize!=args.plan:
        raise PermissionError('a live block requires the exact registered plan ID')
    registration=store.load(store.lookup('registration',args.plan),'registration/1')
    if registration['manifest']!=manifest(store,definition['kind']):
        raise ValueError('sealed pack changed')
    if registration['plan']!=args.plan or registration['definition']!=plan['definition']:
        raise ValueError('wrong registration')
    admission(store,definition,registration['review'])
    effort=json.loads(store.read(definition['common']['effort']))
    current=configure(store,definition['kind'],effort,args.private)
    if subset(current,definition['profiles'],definition['tasks'])!=definition:
        raise ValueError('environment or research inputs changed')
    if not os.getenv('OPENAI_API_KEY'):
        raise PermissionError('provider access unavailable')
    return dispatch(store,args.plan,Judge(store),post,maximum=args.max_runs,
                    allowance=args.inference_usd*10**9,authorization=args.authorize,
                    replacement_for=args.replace)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--archive',type=Path,default=ROOT/'.private/store')
    parser.add_argument('--private',type=Path,default=ROOT/'.private')
    actions=parser.add_subparsers(required=True,dest='action')
    for action in ('preview','register'):
        command=actions.add_parser(action)
        command.add_argument('phase',choices=('calibration','competitor'))
        command.add_argument('--effort',choices=('low','medium'),default='low')
        command.add_argument('--profiles',nargs='+')
        command.add_argument('--tasks',nargs='+')
        if action=='register':
            command.add_argument('--review',type=Path)
    actions.add_parser('status').add_argument('plan')
    run=actions.add_parser('dispatch')
    run.add_argument('plan')
    run.add_argument('--authorize',required=True)
    run.add_argument('--max-runs',type=int,required=True)
    run.add_argument('--inference-usd',type=int,required=True)
    run.add_argument('--replace')
    print(canonical(operate(parser.parse_args())).decode())


if __name__=='__main__':
    main()
