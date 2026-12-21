"""Read the sealed edition and materialize one application-only tree at a time."""
import json
from pathlib import Path

from campaigns.archive import canonical, identity
from campaigns.plans import CATEGORIES
from suite.judge import Judge

ROOT=Path(__file__).resolve().parents[1]
PROFILES=('clean','conventional_go','domain_driven','hexagonal')


def read_edition(directory,commitment):
    folder=Path(directory)
    records={}
    for name in ('edition','reserve'):
        raw=(folder/(name+'.json')).read_bytes()
        if identity(raw)!=commitment[name]:
            raise ValueError('incorrect private pack identity')
        data=json.loads(raw)
        if data.get('schema')!=name+'/1' or canonical(data)!=raw or not data.get('nonce'):
            raise ValueError('invalid private pack')
        records[name]=data
    pack=records['edition']
    if sorted(pack['profiles'])!=list(PROFILES) or set(pack['tasks'])!=CATEGORIES:
        raise ValueError('wrong population')
    for category,task in pack['tasks'].items():
        hidden=task['scenarios']
        if not records['reserve'].get(category) or not task['prompt'].strip():
            raise ValueError('missing assignment or reserve')
        if set(task['keys'])!=set(PROFILES) or hidden['readonly']!=(category=='comprehension'):
            raise ValueError('invalid bindings')
        if set(task['defects'])!=(set(PROFILES) if category=='diagnostics' else set()):
            raise ValueError('invalid defect assignment')
        required={'unchanged'} if hidden['readonly'] else {'new_test','native','scope'}
        for case in hidden['sessions']:
            if not case['commands'] or len(case['commands'])!=len(case['expected']):
                raise ValueError('missing independent answers')
            required.add(case['group'])
        for overlay in hidden['substitutions']:
            required.add(overlay['name'])
        for key in task['keys'].values():
            if not task['criteria'] or required|set(key['answers'])!=set(task['criteria']):
                raise ValueError('incomplete rubric')
    return pack


def sources(store,profile):
    if profile not in PROFILES:
        raise ValueError('unknown profile')
    root=ROOT/'implementations'/profile
    files={}
    for p in sorted(root.rglob('*')):
        if p.is_symlink() or p.is_junction():
            raise ValueError('linked input')
        if p.is_file():
            if p.suffix not in ('.go','.md') and p.name!='go.mod':
                raise ValueError('unregistered input')
            files[p.relative_to(root).as_posix()]=store.put(p.read_bytes().replace(b'\r\n',b'\n'))
    key=store.save(dict(schema='snapshot/1',files=files))
    store.snapshot(key)
    return key


def inject(store,clean,mutation):
    files=dict(store.snapshot(clean))
    path=mutation['path']
    original=store.read(files[path]).decode()
    old,new=mutation['old'],mutation['new']
    if old==new or not old or original.count(old)!=1:
        raise ValueError('ambiguous defect site')
    files[path]=store.put(original.replace(old,new).encode())
    return store.save(dict(schema='snapshot/1',files=files))


def materialize(store,pack):
    judge=Judge(store)
    profiles={}
    tasks={}
    bindings={}
    for name,t in pack['tasks'].items():
        tasks[name]=dict(prompt=store.put(t['prompt'].encode()),evaluator=judge.digest,
                         rubric=store.save(dict(schema='rubric/1',criteria=t['criteria'])),
                         holdout=store.save(t['scenarios']))
    for p in PROFILES:
        clean=sources(store,p)
        guidance=store.snapshot(clean)['README.md']
        profiles[p]=dict(source=clean,guidance=guidance,definition=guidance,tooling=store.save({}))
        bindings[p]={}
        for name,t in pack['tasks'].items():
            base=inject(store,clean,t['defects'][p]) if name=='diagnostics' else clean
            bindings[p][name]=dict(baseline=base,key=store.save(t['keys'][p]))
    return profiles,tasks,bindings
