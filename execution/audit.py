"""Reconcile the controller's normalized run against original observable evidence."""
import json
from evaluation.accounting import total, natural


def reconcile(store, run, definition, slot):
    def read(key):
        return json.loads(store.read(key))

    info=definition['common']
    limits=read(info['resources'])
    tariff=read(info['tariff'])
    start=store.load(store.lookup('start', run['id']),'start/1')
    if start['inputs']!=run['inputs'] or start['started']!=run['started']:
        raise ValueError('start receipt mismatch')
    provider=read(run['provider_log'])
    if definition['kind']!='synthetic':
        from execution.subscription import normalized,guard
        meta=store.load(run['subscription'],'subscription/1')
        iso=meta['isolation']
        if (iso['model']!=read(info['model']) or iso['reasoningEffort']!=read(info['effort'])
                or iso['modelProvider']!='openai' or iso['isolatedDynamicTools'] is not True
                or iso['instructionSources']!=[] or iso['serviceTier']!='default'
                or iso['sandbox']!={'type':'readOnly','networkAccess':False} or not meta['limits']):
            raise ValueError('unverified isolation')
        for limit in meta['limits']:
            guard(dict(type='chatgpt',planType='promax'),limit)
        journal=meta.get('journal')
        for entry in reversed(provider):
            link=read(journal)
            if link['turn']!=entry:
                raise ValueError('journal mismatch')
            journal=link['previous']
        prior={}
        for entry in provider:
            expected,_=normalized(entry['total'],prior,entry['id'],iso['model'],tariff)
            if entry!=expected:
                raise ValueError('usage delta mismatch')
            prior=entry['total']
        if any(s['elapsed_ms']>=limits['by_task_ms'][slot['task']] for s in run['attempts']):
            raise ValueError('late submission')
    if len(provider)!=len(run['requests']):
        raise ValueError('incomplete provider log')
    for original, row in zip(provider,run['requests'],strict=True):
        usage=original['usage'] or {}
        cache=usage.get('input_tokens_details') or {}
        output=usage.get('output_tokens_details') or {}
        if (row.get('billed_nusd') is not None or row['tariff']!=tariff
                or row['request']!=original['id'] or row['parent'] is not None
                or row['input']!=usage.get('input_tokens')
                or row['output']!=usage.get('output_tokens')
                or row['cached']!=cache.get('cached_tokens')
                or row['writes']!=cache.get('cache_write_tokens')
                or row['reasoning']!=output.get('reasoning_tokens')):
            raise ValueError('provider ledger mismatch')
        if run['outcome']!='provider_outage' and original['model']!=read(info['model']):
            raise ValueError('wrong model')
    if len({row['id'] for row in provider})!=len(provider):
        raise ValueError('provider duplication')
    if run['compute_nusd']!=natural(run['elapsed_ms'])*limits['allocation_nusd_per_ms']:
        raise ValueError('allocation cost mismatch')
    if run['research_nusd']!=natural(run['review_ms'])*limits['allocation_nusd_per_ms']:
        raise ValueError('evaluation cost mismatch')
    if run['tool_nusd']!=(None if run['outcome']=='provider_outage' else 0):
        raise ValueError('unexpected tooling fee')
    transcript=read(run['transcript'])
    current=run['inputs']['baseline']
    seen=set()
    for tool in run['tools']:
        if tool['before']!=current:
            raise ValueError('discontinuous edit history')
        current=tool['after']
        if current not in seen:
            store.snapshot(current)
            seen.add(current)
    if current!=transcript['final']:
        raise ValueError('missing final snapshot')
    if slot['task']=='comprehension' and seen-{run['inputs']['baseline']}:
        raise ValueError('read-only task edited')
    if run['outcome']!='infra' and len(run['attempts'])!=len(transcript['submissions']):
        raise ValueError('missing submission')
    for a,s in zip(run['attempts'],transcript['submissions']):
        if a['source']!=s['source'] or store.read(a['output'])!=s['answer'].encode():
            raise ValueError('submission changed')
    processes=read(run['process_log'])
    for process in processes:
        if process['source'] not in seen:
            raise ValueError('process on unobserved snapshot')
        for k in ('wall_ms','peak_bytes','cpu_ns'):
            if process[k] is not None:
                natural(process[k])
    peaks=[p['peak_bytes'] for p in processes]
    return dict(worker_calls=len(processes),worker_cpu_ns=total(p['cpu_ns'] for p in processes),
                worker_peak_bytes=max(peaks) if peaks and None not in peaks else None,
                worker_wall_ms=sum(p['wall_ms'] for p in processes))
