"""Freeze inputs, record individual attempts, seal complete populations, reproduce reports."""
from campaigns.archive import fingerprint
from campaigns.plans import inspect_plan, now
from evaluation.accounting import summarize, aggregate
from evaluation.outcomes import evaluate


def expected(plan_id, plan, definition, index, replacement):
    if type(index)!=int or not 0<=index<len(plan['slots']):
        raise ValueError('undeclared slot')
    if type(replacement)!=int or not 0<=replacement<=definition['limits']['replacements']:
        raise ValueError('undeclared replacement')
    slot = plan['slots'][index]
    profile, task = slot['profile'], slot['task']
    binding = definition['bindings'][profile][task]
    return dict(plan=plan_id, index=index, replacement=replacement, cell=slot['cell'],
                baseline=binding['baseline'], evaluator=definition['tasks'][task]['evaluator'],
                environment=definition['common']['environment'], model=definition['common']['model'])


def audit_run(store, run, spec, definition, slot):
    if run['schema']!='observation/1' or run['inputs']!=spec:
        raise ValueError('stale observation inputs')
    if run['cell']!=spec['cell'] or run['id']!=fingerprint(spec):
        raise ValueError('incorrect identity')
    for key in ('transcript','process_log','provider_log'):
        store.read(run[key])
    if run.get('invalidation_evidence') and not store.read(run['invalidation_evidence']):
        raise ValueError('empty invalidation')
    rubric = store.load(definition['tasks'][slot['task']]['rubric'],'rubric/1')
    for attempt in run['attempts']:
        store.snapshot(attempt['source'])
        store.read(attempt['output'])
        verdict = store.load(attempt['verdict'],'judgment/1')
        if (verdict['run']!=run['id'] or verdict['source']!=attempt['source']
                or verdict['evaluator']!=spec['evaluator'] or verdict['output']!=attempt['output']):
            raise ValueError('stale or substituted judgment')
        for fact in verdict['observations'].values():
            if not store.read(fact['evidence']):
                raise ValueError('empty observation evidence')
        result = evaluate(rubric['criteria'],verdict['observations'],None,run['elapsed_ms'])
        if result['accepted'] is not attempt['accepted']:
            raise ValueError('acceptance contradiction')
    row = summarize(run)
    if run.get('controller')=='runner/1':
        from execution.audit import reconcile
        row.update(reconcile(store,run,definition,slot))
    elif definition['kind']!='synthetic':
        raise ValueError('missing controller evidence')
    return row


def receipt(store, key, index, replacement, run):
    plan, definition = inspect_plan(store,key)
    spec = expected(key,plan,definition,index,replacement)
    audit_run(store, run, spec, definition, plan['slots'][index])
    previous = None
    if replacement:
        prior = expected(key,plan,definition,index,replacement-1)
        previous = store.lookup('receipt',fingerprint(prior))
        prior_row, _ = verify_receipt(store,previous,prior,definition,plan['slots'][index])
        if prior_row['valid']:
            raise ValueError('valid outcomes cannot be replaced')
    claim = store.save(dict(schema='receipt/1', recorded=now(), observation=store.save(run),
                            previous=previous))
    store.pin('receipt', fingerprint(spec), claim)
    return claim


def verify_receipt(store, claim, spec, definition, slot):
    record = store.load(claim,'receipt/1')
    run = store.load(record['observation'],'observation/1')
    row = audit_run(store,run,spec,definition,slot)
    return row, run


def population(store,key, chains):
    plan, definition = inspect_plan(store,key)
    if len(chains)!=len(plan['slots']):
        raise ValueError('incomplete population')
    rows = []
    owners = {}
    for index, chain in enumerate(chains):
        slot = plan['slots'][index]
        previous = None
        if not chain:
            raise ValueError('missing observation')
        for replacement, claim in enumerate(chain):
            spec = expected(key,plan,definition,index,replacement)
            if store.lookup('receipt',fingerprint(spec))!=claim:
                raise ValueError('receipt substitution')
            if store.load(claim,'receipt/1')['previous']!=previous:
                raise ValueError('broken replacement chain')
            row, run = verify_receipt(store,claim,spec,definition,slot)
            for usage in run['requests']:
                if owners.setdefault(usage['request'],run['id'])!=run['id']:
                    raise ValueError('usage was assigned to multiple runs')
            if row['valid'] and replacement!=len(chain)-1:
                raise ValueError('outcome selection')
            rows.append(dict(**row, evidence=claim, profile=slot['profile'], task=slot['task'],
                             slot=index, replacement=replacement))
            previous=claim
        if not row['valid'] and len(chain)<=definition['limits']['replacements']:
            raise ValueError('replacement required')
    return rows


def seal(store, key):
    plan, definition = inspect_plan(store,key)
    chains = []
    for index, slot in enumerate(plan['slots']):
        chain = []
        for replacement in range(1+definition['limits']['replacements']):
            spec = expected(key,plan,definition,index,replacement)
            claim = store.lookup('receipt',fingerprint(spec))
            chain.append(claim)
            row, _ = verify_receipt(store,claim,spec,definition,slot)
            if row['valid']:
                break
        chains.append(chain)
    rows = population(store,key,chains)
    record = dict(schema='seal/1', plan=key, chains=chains, observations=fingerprint(rows))
    sealed = store.save(record)
    store.pin('seal',key,sealed)
    return sealed


def verify_seal(store, sealed):
    record = store.load(sealed,'seal/1')
    if store.lookup('seal',record['plan'])!=sealed:
        raise ValueError('unregistered seal')
    rows = population(store,record['plan'],record['chains'])
    if fingerprint(rows)!=record['observations']:
        raise ValueError('derived observations changed')
    plan, definition = inspect_plan(store,record['plan'])
    return record,definition,rows


def correct(store, original, reason, evidence, successor=None):
    store.load(original,'seal/1')
    if not reason.strip() or not store.read(evidence):
        raise ValueError('correction requires evidence')
    if successor is not None:
        verify_seal(store, successor)
        cursor = successor
        while cursor:
            if cursor==original:
                raise ValueError('circular correction')
            cursor = correction(store,cursor)
            if cursor:
                cursor = store.load(cursor,'correction/1')['successor']
    record = store.save(dict(schema='correction/1', original=original, reason=reason,
                             evidence=evidence, successor=successor, recorded=now()))
    store.pin('correction',original,record)
    return record


def correction(store, sealed):
    try:
        key = store.lookup('correction',sealed)
    except FileNotFoundError:
        return None
    record = store.load(key,'correction/1')
    if record['original']!=sealed:
        raise ValueError('correction reference mismatch')
    store.read(record['evidence'])
    return key


def report(store,sealed):
    record,definition,rows = verify_seal(store,sealed)
    cells = sorted({r['cell'] for r in rows})
    summaries = [aggregate([r for r in rows if r['cell']==cell]) for cell in cells]
    notice = correction(store,sealed)
    complete = all(s['valid']==definition['limits']['repetitions'] for s in summaries)
    # Only allowlisted metadata and aggregate telemetry cross the reporting boundary.
    return dict(schema='report/1', seal=sealed, plan=record['plan'], kind=definition['kind'],
                conditions=fingerprint(definition['common']), correction=notice,
                complete=complete, rows=rows, cells=summaries,
                limitations=['One fixed task per cell','Repeated agent runs do not estimate human performance',
                             'Concealed artifacts require controlled access'])
