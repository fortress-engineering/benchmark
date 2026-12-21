"""Resume the frozen order without dropping failed, aborted or incomplete attempts."""
from campaigns.archive import fingerprint
from campaigns.history import (expected, verify_receipt, verify_seal, correction, seal)
from campaigns.plans import inspect_plan
from execution.runner import execute_slot
from suite.calibration import qualify


def calibration_status(store, sealed, target):
    _, definition, rows=verify_seal(store,sealed)
    if definition['kind']!='calibration' or correction(store,sealed):
        raise ValueError('active neutral calibration required')
    for field in ('harness','environment','tools','model','resources','dependencies',
                  'tariff','protocol','metrics'):
        if definition['common'][field]!=target['common'][field]:
            raise ValueError('calibration mismatch: '+field)
    return qualify(rows),definition['common']['effort']


def admission(store, definition, review):
    if definition['kind']=='calibration' and definition['common']['effort']==store.save('low'):
        return
    if not review or not review.get('reviewer') or not review.get('reason'):
        raise ValueError('document calibration evidence and disposition')
    passed, effort=calibration_status(store,review['seal'],definition)
    if definition['kind']=='calibration':
        if passed or effort!=store.save('low') or review['decision']!='systematic_limitation':
            raise ValueError('medium requires failed low and a documented reasoning limitation')
    elif not passed or review['decision']!='qualified' or effort!=definition['common']['effort']:
        raise ValueError('not qualified')


def pending(store,key,plan,definition):
    for index,slot in enumerate(plan['slots']):
        previous=None
        for retry in range(definition['limits']['replacements']+1):
            spec=expected(key,plan,definition,index,retry)
            run_id=fingerprint(spec)
            try:
                claim=store.lookup('receipt',run_id)
            except FileNotFoundError:
                try:
                    store.lookup('start',run_id)
                except FileNotFoundError:
                    yield index,retry,previous
                    break
                raise ValueError('started without receipt, investigate '+run_id)
            record=store.load(claim,'receipt/1')
            if record['previous']!=previous:
                raise ValueError('wrong replacement lineage')
            row,_=verify_receipt(store,claim,spec,definition,slot)
            if row['valid']:
                break
            if row['outcome'] in ('invalid_task','isolation'):
                raise ValueError('integrity review required')
            previous=claim


def dispatch(store,key,judge,transport,*,maximum,authorization=None,
             replacement_for=None):
    plan,definition=inspect_plan(store,key)
    if type(maximum)!=int or maximum<1:
        raise ValueError('require positive block limits')
    if definition['kind']!='synthetic' and maximum>1:
        from concurrent.futures import ThreadPoolExecutor
        from execution.subscription import Codex
        if transport is not Codex or authorization!=key:
            raise PermissionError('unauthorized transport')
        todo=list(pending(store,key,plan,definition))
        completed=[]
        while todo and len(completed)<maximum:
            batch=todo[:min(4,maximum-len(completed))]
            if batch[0][2] and replacement_for!=batch[0][2]:
                return dict(state='review',invalid=batch[0][2],receipts=completed)
            if batch[0][2]:
                batch=batch[:1]
            else:
                batch=batch[:next((i for i,x in enumerate(batch) if x[2]),len(batch))]
            with ThreadPoolExecutor(max_workers=len(batch)) as pool:
                jobs=[pool.submit(execute_slot,store,key,i,r,judge,transport,authorization)
                      for i,r,_ in batch]
            invalid=[]
            for (i,r,_),job in zip(batch,jobs,strict=True):
                claim=job.result()
                completed.append(claim)
                row,_=verify_receipt(store,claim,expected(key,plan,definition,i,r),
                                     definition,plan['slots'][i])
                if not row['valid']:
                    invalid.append(claim)
            todo=todo[len(batch):]
            if invalid:
                return dict(state='review',invalid=invalid,receipts=completed)
        if todo:
            return dict(state='block_limit',receipts=completed,next_slot=todo[0][0])
        return dict(state='sealed',seal=seal(store,key),receipts=completed)
    completed=[]
    for index,retry,previous in pending(store,key,plan,definition):
        if len(completed)>=maximum:
            return dict(state='block_limit',receipts=completed,next_slot=index)
        if previous is not None and previous!=replacement_for:
            return dict(state='review',invalid=previous,receipts=completed)
        claim=execute_slot(store,key,index,retry,judge,transport,authorization)
        completed.append(claim)
        spec=expected(key,plan,definition,index,retry)
        row,_=verify_receipt(store,claim,spec,definition,plan['slots'][index])
        if not row['valid']:
            return dict(state='review',invalid=claim,receipts=completed)
    return dict(state='sealed',seal=seal(store,key),receipts=completed)
