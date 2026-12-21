"""Private evidence products. Never export these directly to the website."""
import argparse
from collections import defaultdict
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

from campaigns.archive import Archive, canonical
from campaigns.history import verify_seal, correction
from campaigns.plans import inspect_plan
from evaluation.architecture import convergence
from evaluation.intrinsic import inspect_snapshot
from evaluation.outcomes import evaluate, changes

ROLES = ['entry','coordination','policy','persistence','delivery','verification','shared','other']
CATALOG = dict(owner=ROLES, decomposition=['inline','function','type','package','multiple','other'],
               placement=['existing_file','new_sibling','new_package','multiple','other'],
               dependency=['direct','injected','event','mixed','none','other'],
               contract=['implicit','function','interface','message','mixed','other'],
               interface=['existing','extended','new','multiple','other'],
               workflow=None, state=['stateless','local','shared','external','mixed','other'],
               data_owner=ROLES, verification=['unit','component','system','multiple','none','other'])
RELATIONS = ['calls','implements','reads','writes','verifies','emits']


def inventory(store, source, parser):
    with TemporaryDirectory() as temp:
        root = Path(temp)/'source'
        store.snapshot(source, root)
        return inspect_snapshot(root, parser)


def baseline(store, plan, parser):
    _, definition = inspect_plan(store, plan)
    return dict(schema='baseline/1', plan=plan, profiles={
        p:dict(source=d['source'], observations=inventory(store,d['source'],parser))
        for p,d in definition['profiles'].items()})


def analyze(store, seal, parser):
    _, definition, rows = verify_seal(store,seal)
    inventories, runs, sheets = {}, {}, {}

    def scan(key):
        if key not in inventories:
            try:
                inventories[key] = inventory(store,key,parser)
            except (ValueError,subprocess.CalledProcessError,UnicodeError):
                inventories[key] = None
        return inventories[key]

    for row in rows:
        ref = store.load(row['evidence'],'receipt/1')
        run = store.load(ref['observation'],'observation/1')
        criteria = store.load(definition['tasks'][row['task']]['rubric'],'rubric/1')['criteria']
        before = scan(run['inputs']['baseline'])
        attempts = []
        for item in run['attempts']:
            verdict = store.load(item['verdict'],'judgment/1')
            after = scan(item['source'])
            attempts.append(dict(source=item['source'], verdict=item['verdict'],
                delta=changes(before,after) if before and after else None,
                outcome=evaluate(criteria,verdict['observations'],row['development_nusd'],row['elapsed_ms'])))
        runs[row['id']] = dict(receipt=row['evidence'], cell=row['cell'], valid=row['valid'],
                              task=row['task'], attempts=attempts)
        if row['valid'] and row['task']!='comprehension' and attempts:
            for a in (attempts[0],attempts[-1]):
                sheets[row['id']+'/'+a['source']] = dict(adherent=None, reviewer=None, evidence=None,
                    decisions=dict.fromkeys(CATALOG), edges=None)
    return dict(schema='analysis/1', seal=seal, correction=correction(store,seal),
                inventories=inventories, runs=runs, template=dict(schema='coding/1',seal=seal,
                catalog=CATALOG, sheets=sheets))


def adjudicate(data, review):
    template = data['template']
    if ({k:v for k,v in review.items() if k!='sheets'} !=
            {k:v for k,v in template.items() if k!='sheets'} or
            review['sheets'].keys()!=template['sheets'].keys()):
        raise ValueError('changed study or missing review')
    cells = defaultdict(list)
    for uid,run in data['runs'].items():
        if not run['valid'] or run['task']=='comprehension':
            continue
        item = dict(id=uid,cell=run['cell'],first=None,final=None)
        if run['attempts']:
            for name,i in [('first',0),('final',-1)]:
                a = run['attempts'][i]
                sheet = review['sheets'][uid+'/'+a['source']]
                if not sheet.get('reviewer') or not sheet.get('evidence') or 'accepted' in sheet:
                    raise ValueError('independent architectural review required')
                for src,rel,dst in sheet['edges'] or []:
                    if src not in ROLES or dst not in ROLES or rel not in RELATIONS:
                        raise ValueError('unknown relationship')
                item[name] = dict(sheet,accepted=a['outcome']['accepted'])
        cells[item['cell']].append(item)
    return {k:convergence(v,CATALOG) for k,v in cells.items()}


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument('archive',type=Path)
    cli.add_argument('identity')
    group = cli.add_mutually_exclusive_group()
    group.add_argument('--baseline',action='store_true')
    group.add_argument('--review',type=Path)
    args = cli.parse_args()
    store = Archive(args.archive)
    with TemporaryDirectory() as temp:
        parser = Path(temp)/'parse.exe'
        subprocess.run(['go','build','-o',str(parser),'.'],check=True,
                       cwd=Path(__file__).resolve().parents[1]/'evaluation/go_inventory')
        data = (baseline if args.baseline else analyze)(store,args.identity,parser)
        if args.review:
            review = json.loads(args.review.read_bytes())
            data.update(convergence=adjudicate(data,review), review=store.save(review))
        result = dict(evidence=store.save(data))
        if 'template' in data and not args.review:
            result['template'] = data['template']
        print(canonical(result).decode())


if __name__=='__main__':
    main()
