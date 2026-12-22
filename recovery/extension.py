"""Single-slot extension for independently verified exhausted outages only."""
import argparse
import json
from pathlib import Path

from campaigns.archive import fingerprint, canonical
from campaigns.history import expected, verify_receipt, verify_seal
from campaigns.operator import subset, manifest
from campaigns.plans import freeze, inspect_plan, now
from campaigns.registration import configure
from campaigns.replica import Replicated
from campaigns.scheduler import admission, dispatch
from execution.subscription import Codex
from suite.judge import Judge


def eligibility(store, original, index):
    plan,definition=inspect_plan(store,original)
    if definition['kind']!='competitor' or definition['limits']!={'repetitions':5,'replacements':1}:
        raise ValueError('expected the original competitor plan')
    if not 0<=index<len(plan['slots']):
        raise ValueError('unknown slot')
    slot=plan['slots'][index]
    receipts=[]
    for retry in range(2):
        spec=expected(original,plan,definition,index,retry)
        key=store.lookup('receipt',fingerprint(spec))
        record=store.load(key,'receipt/1')
        row,run=verify_receipt(store,key,spec,definition,slot)
        if row['valid'] or row['outcome']!='provider_outage' or record['previous']!=(receipts or [None])[-1]:
            raise ValueError('only two linked, invalid provider attempts qualify')
        if json.loads(store.read(run['invalidation_evidence']))['error']!='incomplete turn: failed':
            raise ValueError('requires separate investigation')
        receipts.append(key)
    sub=subset(definition,[slot['profile']],[slot['task']])
    sub['limits']=dict(repetitions=1,replacements=0)
    return sub,dict(schema='recovery/1',original=original,index=index,cell=slot['cell'],
                    receipts=receipts,definition=fingerprint(sub))


def check(store,original,index,key):
    sub,entry=eligibility(store,original,index)
    reg=store.load(store.lookup('registration',key),'registration/1')
    plan,actual=inspect_plan(store,key)
    if (reg['plan']!=key or reg['definition']!=plan['definition'] or reg['recovery']!=entry
            or actual!=sub or len(plan['slots'])!=1 or plan['seed']!=fingerprint(entry)
            or store.lookup('registration',fingerprint(entry))!=key):
        raise ValueError('wrong recovery lineage')
    return reg


def operate(store,original,index,private,authorize=None):
    sub,entry=eligibility(store,original,index)
    registration=store.load(store.lookup('registration',original),'registration/1')
    admission(store,sub,registration['review'])
    fresh=configure(store,'competitor',json.loads(store.read(sub['common']['effort'])),private)
    if (fresh!=inspect_plan(store,original)[1] or manifest(store,'competitor')!=registration['manifest']
            or eligibility(store.replica,original,index)!=(sub,entry)):
        raise ValueError('input or retention mismatch')
    identity=fingerprint(entry)
    if authorize is None:
        key=freeze(store,sub,identity)
        store.pin('registration',identity,key)
        store.pin('registration',key,store.save(dict(registration,plan=key,definition=entry['definition'],
              reviewed=now(),recovery=entry,authority='one separate recovery slot per exhausted slot')))
        check(store,original,index,key)
        return dict(plan=key,link=identity)
    check(store,original,index,authorize)
    check(store.replica,original,index,authorize)
    return dispatch(store,authorize,Judge(store),Codex,maximum=1,authorization=authorize)


def joined(store,primary,extensions):
    """Preserve all rows and both identities. Use the original cell for analysis only."""
    record,definition,rows=verify_seal(store,primary)
    original=record['plan']
    plan,_=inspect_plan(store,original)
    if len(set(extensions))!=len(extensions):
        raise ValueError('duplicate extension')
    result=[dict(r,origin=primary,original_slot=r['slot']) for r in rows]
    for sealed in extensions:
        extra,_,items=verify_seal(store,sealed)
        key=extra['plan']
        entry=store.load(store.lookup('registration',key),'registration/1')['recovery']
        i=entry['index']
        check(store,original,i,key)
        item,=items
        result.append(dict(item,origin=sealed,original_slot=i,cell=entry['cell'],source_cell=item['cell']))
    for i in range(len(plan['slots'])):
        if sum(r['valid'] for r in result if r['original_slot']==i)!=1:
            raise ValueError('incomplete or duplicated population')
    if len({r['id'] for r in result})!=len(result):
        raise ValueError('duplicate run')
    return result


if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive',type=Path)
    parser.add_argument('mirror',type=Path)
    parser.add_argument('original')
    parser.add_argument('index',type=int)
    parser.add_argument('--authorize')
    parser.add_argument('--private',type=Path,default=Path('.private'))
    args=parser.parse_args()
    print(canonical(operate(Replicated(args.archive,args.mirror),args.original,args.index,
                            args.private,args.authorize)).decode())
