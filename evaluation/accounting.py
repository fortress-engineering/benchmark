"""Observable run accounting v1. Currency is integer nanodollars."""
from math import sqrt
from statistics import median, stdev, quantiles

VALID = {'success', 'incorrect', 'regression', 'timeout', 'abandoned', 'tool_failure'}
INVALID = {'infra', 'provider_outage', 'isolation', 'invalid_task', 'operator_abort'}
FIELDS = ('input', 'cached', 'writes', 'output', 'reasoning')
STAGES = {'model','explore','edit','build','verify','certify','correct','idle','other'}


def natural(n):
    if type(n) is not int or n < 0:
        raise ValueError('nonnegative integer required')
    return n


def total(values):
    numbers = list(values)
    return None if None in numbers else sum(numbers)


def charges(events):
    """One exclusive record per billable request. Parent links are lineage only."""
    requests = {}
    for event in events:
        key = event['request']
        if not key or event['scope'] != 'exclusive':
            raise ValueError('require exclusive request identities')
        if requests.setdefault(key, event) != event:
            raise ValueError('conflicting request')
    costs = []
    for key, event in requests.items():
        chain = set()
        cursor = key
        while cursor is not None:
            if cursor not in requests or cursor in chain:
                raise ValueError('broken invocation ancestry')
            chain.add(cursor)
            cursor = requests[cursor]['parent']
        for field in FIELDS:
            if event[field] is None:
                if event['absence'].get(field) not in {'missing','unavailable','not_applicable','invalid'}:
                    raise ValueError('unspecified absence')
            else:
                natural(event[field])
        gross, cached, writes, output, reasoning = (event[k] for k in FIELDS)
        if None not in (output, reasoning) and reasoning > output:
            raise ValueError('reasoning exceeds output')
        known = sum(x for x in (cached,writes) if x is not None)
        if gross is not None and known>gross:
            raise ValueError('cache breakdown exceeds gross input')
        billed = event.get('billed_nusd')
        if billed is not None:
            costs.append(natural(billed))
        elif None in (gross, cached, writes, output) or not event.get('tariff'):
            costs.append(None)
        else:
            rates = event['tariff']
            quantities = dict(uncached=gross-cached-writes, cached=cached,
                              writes=writes, output=output)
            costs.append(sum(natural(rates[k])*v for k,v in quantities.items()))
    return dict(invocations=len(requests), delegated=sum(e['parent'] is not None for e in requests.values()),
                inference_nusd=total(costs),
                **{key:total(e[key] for e in requests.values()) for key in FIELDS})


def union(intervals):
    end = amount = 0
    for left, right in sorted(intervals):
        amount += max(0, right-max(end,left))
        end = max(end,right)
    return amount


def duration(elapsed_ms, spans):
    natural(elapsed_ms)
    stages = {k:[] for k in sorted(STAGES)}
    for phase, start, end in spans:
        if phase not in stages or not natural(start) <= natural(end) <= elapsed_ms:
            raise ValueError('invalid stage interval')
        stages[phase].append((start,end))
    times = {k:union(v) for k,v in stages.items()}
    overlap_free = union([span for v in stages.values() for span in v])
    return dict(elapsed_ms=elapsed_ms, stages_ms=times, overlapping_ms=sum(times.values())-overlap_free,
                unclassified_ms=elapsed_ms-overlap_free)


def summarize(run):
    outcome = run['outcome']
    if outcome not in VALID | INVALID:
        raise ValueError('unknown outcome')
    attempts = run['attempts']
    if any(type(a['accepted']) is not bool for a in attempts):
        raise ValueError('invalid submission judgment')
    success = outcome=='success'
    if outcome in VALID and success != bool(attempts and attempts[-1]['accepted']):
        raise ValueError('outcome contradicts acceptance')
    if outcome in INVALID and not run.get('invalidation_evidence'):
        raise ValueError('invalidations require evidence')
    billing = charges(run['requests'])
    for key in ('compute_nusd','tool_nusd','research_nusd'):
        if run[key] is not None:
            natural(run[key])
    cost = total([billing['inference_nusd'],run['compute_nusd'],run['tool_nusd']])
    resources = duration(run['elapsed_ms'],run['spans'])
    reads = [p for t in run['tools'] for p in t['paths_read']]
    if run.get('subscription') and (outcome in INVALID or not run['requests']):
        cost=None
    if run.get('outside_tariff'):
        cost=None
        billing['inference_nusd']=None
    if run.get('incomplete_usage'):
        cost=None
        billing.update({k:None for k in (*FIELDS,'inference_nusd','invocations')})
    return dict(schema='run/1', cost_basis=('estimated_api_equivalent' if run.get('subscription') else 'fixture'),
                actual_subscription_nusd=None, review_ms=run.get('review_ms'), id=run['id'], cell=run['cell'], valid=outcome in VALID,
                outcome=outcome, accepted=success, submissions=len(attempts),
                corrections=max(0,len(attempts)-1),
                first_accepted=bool(attempts and attempts[0]['accepted']),
                development_nusd=cost, all_nusd=total([cost,run['research_nusd']]),
                tools=len(run['tools']), searches=sum(t['action']=='search' for t in run['tools']),
                retrieved_bytes=sum(natural(t['bytes']) for t in run['tools']),
                distinct_paths=len(set(reads)), revisits=len(reads)-len(set(reads)),
                **billing, **resources)


def wilson(successes, n):
    if natural(successes)>natural(n):
        raise ValueError('inconsistent sample')
    if not n:
        return None
    z = 1.959963984540054
    p = successes/n
    centre = (successes+z*z/2)/(n+z*z)
    half = z*sqrt(n*p*(1-p)+z*z/4)/(n+z*z)
    return [max(0,centre-half),min(1,centre+half)]


def stats(values):
    data = [v for v in values if v is not None]
    result = dict(observed=len(data), missing=len(values)-len(data))
    if not data:
        return result
    quartiles = quantiles(data,n=4,method='inclusive') if len(data)>1 else None
    return dict(**result, minimum=min(data),maximum=max(data),median=median(data),
                sample_sd=stdev(data) if len(data)>1 else None,
                iqr=quartiles[2]-quartiles[0] if quartiles else None)


def aggregate(rows):
    if not rows or len({r['id'] for r in rows})!=len(rows) or len({r['cell'] for r in rows})!=1:
        raise ValueError('one nonempty cell with distinct run ids required')
    valid = [r for r in rows if r['valid']]
    n = len(valid)
    successes = sum(r['accepted'] for r in valid)
    spend = total(r['development_nusd'] for r in valid)
    fields = ['development_nusd','elapsed_ms','invocations','retrieved_bytes','distinct_paths',
              'corrections', *FIELDS]
    return dict(schema='summary/1', cell=rows[0]['cell'], observed_runs=len(rows),
                invalid=[r['id'] for r in rows if not r['valid']], valid=n, successes=successes,
                completion=successes/n if n else None, wilson95=wilson(successes,n),
                first_completion=sum(r['first_accepted'] for r in valid)/n if n else None,
                valid_development_nusd=spend, all_attempts_nusd=total(r['all_nusd'] for r in rows),
                per_success_nusd=spend/successes if successes and spend is not None else None,
                variability={k:stats([r[k] for r in valid]) for k in fields})
