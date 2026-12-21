"""Versioned registration for the neutral and competitor phases."""
import json
import platform
import sys

from campaigns.archive import fingerprint
from campaigns.plans import schedule, verify_definition
from execution.runner import harness_digest
from execution.sandbox import docker
from execution.worker import IMAGE
from execution.workspace import COMMANDS
from suite.pack import ROOT, read_edition, materialize
from suite import calibration


def environment():
    docker_version=docker('version','--format','{{.Server.Version}}').decode().strip()
    image=docker('image','inspect',IMAGE,'--format','{{.Id}}').decode().strip()
    host=json.loads(docker('info','--format','{{json .}}'))
    from execution.subscription import client_id
    return dict(client=client_id(),image=IMAGE,image_id=image,engine=docker_version,python=sys.version,
                platform=platform.platform(),architecture=host['Architecture'],
                kernel=host['KernelVersion'],cpus=host['NCPU'],memory=host['MemTotal'],
                cgroup=host['CgroupVersion'],network='none',cache='fresh')


def bundle(store, folders, extensions):
    return store.save({p.relative_to(ROOT).as_posix():store.put(p.read_bytes().replace(b'\r\n',b'\n'))
                       for name in folders for p in sorted((ROOT/name).rglob('*'))
                       if p.is_file() and p.suffix in extensions and p != ROOT/'suite/commitment.json'})


def configure(store,phase,effort,private,*,host=None):
    if phase not in ('calibration','competitor') or effort not in ('low','medium'):
        raise ValueError('unsupported configuration')
    config=json.loads((ROOT/'campaigns/settings.json').read_bytes())
    common=dict(model=store.save(config['model']),effort=store.save(effort),
                resources=store.save(config['resources']),tariff=store.save(config['tariff']),
                tools=store.save(COMMANDS),environment=store.save(host or environment()),
                harness=store.save(harness_digest()),
                metrics=bundle(store,['evaluation'],{'.md','.py','.go','.mod'}),
                dependencies=store.save(dict(image=IMAGE,go='local',proxy='off',modules='stdlib')),
                protocol=bundle(store,['campaigns','execution','suite','publication','research'],
                                {'.md','.py','.json'}))
    instructions=config['instructions']
    if phase=='calibration':
        profiles,tasks,bindings=calibration.prepare(store,effort)
        common['edition']=store.save(dict(phase=phase,effort=effort,version=1))
        common['application']=store.put((ROOT/'suite/calibration.py').read_bytes().replace(b'\r\n',b'\n'))
        common['dataset']=store.save(bindings)
    else:
        commitment=json.loads((ROOT/'suite/commitment.json').read_bytes())
        pack=read_edition(private,commitment)
        profiles,tasks,bindings=materialize(store,pack)
        common['edition']=store.save(dict(series='orders',version=1))
        common['application']=store.put((ROOT/'application/contract.md').read_bytes().replace(b'\r\n',b'\n'))
        common['dataset']=store.save(dict(scope='task-local',field='holdout',version=1))
        instructions+='\n\n'+store.read(common['application']).decode()
    common['instructions']=store.put(instructions.encode())
    definition=dict(schema='definition/1',kind=phase,common=common,profiles=profiles,
                    tasks=tasks,bindings=bindings,limits=dict(
                        repetitions=1 if phase=='calibration' else config['replications'],
                        replacements=config['replacements']))
    verify_definition(store,definition)
    return definition


def preview(store, definition):
    slots=schedule(definition,fingerprint('layout-only'))
    resources=json.loads(store.read(definition['common']['resources']))
    n=len(slots)
    return dict(schema='preview/1',kind=definition['kind'],definition=store.save(definition),
                slots=n,cells=len({s['cell'] for s in slots}),
                max_attempts=n*(1+definition['limits']['replacements']),
                planned_agent_hours=sum(resources['by_task_ms'][s['task']] for s in slots)/3600000)
