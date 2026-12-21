"""Plan identities, blocked randomization and conservative requalification."""
import random
import re
from datetime import datetime, timezone
from itertools import product

from campaigns.archive import fingerprint, check_id

COMMON = {'edition', 'protocol', 'application', 'dataset', 'instructions', 'model', 'effort',
          'harness', 'tools', 'environment', 'resources', 'dependencies', 'metrics', 'tariff'}
PROFILE = {'definition', 'source', 'tooling', 'guidance'}
TASK = {'prompt', 'evaluator', 'rubric', 'holdout'}
CATEGORIES = {'comprehension','development','modification','diagnostics'}


def now():
    return datetime.now(timezone.utc).isoformat()


def label(value):
    if not isinstance(value, str) or not re.fullmatch('[a-z][a-z0-9_]{0,47}', value):
        raise ValueError('invalid public identifier')
    return value


def verify_definition(store, definition):
    if set(definition) != {'schema','kind','common','profiles','tasks','bindings','limits'}:
        raise ValueError('incomplete or unknown research definition')
    if definition['schema'] != 'definition/1' or definition['kind'] not in ('synthetic','competitor','calibration'):
        raise ValueError('unknown research scope')
    profiles, tasks = definition['profiles'], definition['tasks']
    if not profiles or not tasks:
        raise ValueError('empty comparison')
    if definition['kind']=='competitor' and set(profiles)-{
            'clean','domain_driven','conventional_go','hexagonal'}:
        raise ValueError('unqualified profile')
    if not set(tasks) <= CATEGORIES:
        raise ValueError('unknown task')
    def validate(refs, keys):
        if keys != set(refs):
            raise ValueError('missing or unexpected freeze fields')
        for name, digest in refs.items():
            if not store.read(digest):
                raise ValueError('empty artifact: '+name)
    validate(definition['common'], COMMON)
    for name, profile in profiles.items():
        label(name)
        validate(profile, PROFILE)
        store.snapshot(profile['source'])
    for task in tasks.values():
        validate(task, TASK)
    bindings = definition['bindings']
    if set(bindings) != set(profiles):
        raise ValueError('missing profile bindings')
    for profile, entries in bindings.items():
        if set(entries)!=set(tasks):
            raise ValueError('missing cell bindings')
        for name, binding in entries.items():
            validate(binding, {'baseline','key'})
            store.snapshot(binding['baseline'])
            if name != 'diagnostics' and binding['baseline'] != profiles[profile]['source']:
                raise ValueError('unexpected baseline substitution')
    limits = definition['limits']
    if set(limits) != {'repetitions','replacements'} or any(type(x)!=int for x in limits.values()):
        raise ValueError('invalid replication policy')
    if not 1 <= limits['repetitions'] <= 100 or not 0 <= limits['replacements'] <= 10:
        raise ValueError('unbounded replication policy')


def conditions(definition, profile, task):
    return dict(common=definition['common'], kind=definition['kind'],
                profile=definition['profiles'][profile], task=definition['tasks'][task],
                binding=definition['bindings'][profile][task], limits=definition['limits'])


def schedule(definition, seed):
    check_id(seed)
    rng = random.Random(int(seed, 16))
    result = []
    pairs = sorted(product(definition['profiles'], definition['tasks']))
    for repetition in range(definition['limits']['repetitions']):
        block = list(pairs)
        rng.shuffle(block)
        for profile, task in block:
            result.append(dict(profile=profile, task=task, repetition=repetition,
                               cell=fingerprint([profile,task,conditions(definition,profile,task)])))
    return result


def freeze(store, definition, seed):
    verify_definition(store, definition)
    plan = dict(schema='plan/1', created=now(), definition=store.save(definition),
                seed=seed, slots=schedule(definition,seed))
    key = store.save(plan)
    store.pin('plan', key, key)
    return key


def inspect_plan(store, key):
    if store.lookup('plan', key)!=key:
        raise ValueError('unregistered plan')
    plan = store.load(key,'plan/1')
    definition = store.load(plan['definition'],'definition/1')
    verify_definition(store, definition)
    if plan['slots']!=schedule(definition, plan['seed']):
        raise ValueError('invalid allocation')
    return plan, definition


def requalify(old, new, *, model_status, exposed=()):
    """Compare verified definitions. Eligibility must also have current drift evidence."""
    rows = []
    for profile, task in sorted(product(new['profiles'],new['tasks'])):
        reasons = []
        if profile not in old['profiles'] or task not in old['tasks']:
            reasons.append('new_cell')
        else:
            a,b = (conditions(d,profile,task) for d in (old,new))
            for field in a:
                if isinstance(a[field],dict):
                    reasons.extend(field+'.'+k for k in sorted(a[field]) if a[field][k]!=b[field][k])
                elif a[field]!=b[field]:
                    reasons.append(field)
        if model_status!='verified':
            reasons.append('unverified_model_continuity')
        if task in exposed:
            reasons.append('retire_exposed_task')
        rows.append(dict(profile=profile,task=task,reuse=not reasons,reasons=reasons))
    return rows
