"""External, data-driven assignment evaluator. No assignment text is embedded here."""
import json
from pathlib import Path

from campaigns.archive import canonical, identity
from execution.sandbox import execute


def strict(raw):
    def unique(pairs):
        obj=dict(pairs)
        if len(obj)!=len(pairs):
            raise ValueError('duplicate key')
        return obj
    def reject(_):
        raise ValueError('non-finite value')
    return json.loads(raw, object_pairs_hook=unique, parse_constant=reject)


def answers(raw, expected):
    try:
        response=strict(raw)
        if not isinstance(response,dict):
            response={}
        return {k:k in response and canonical(response[k])==canonical(v)
                for k,v in expected.items()}
    except (RecursionError,ValueError):
        return dict.fromkeys(expected,False)


# The worker sees only the command stream. Expectations and grading stay outside.
# Each base64 line contains a complete stdin transcript for one fresh process.
DRIVER = """set -eu
go build -o /tmp/subject .
while IFS= read -r batch; do
  printf '%s' "$batch" | base64 -d | /tmp/subject
  printf '\\036\\n'
done
"""


def grade_stream(result, sessions):
    if not sessions:
        raise ValueError('empty scenario population')
    failed=[]
    if result['reason'] or result['exit']:
        return list(range(len(sessions)))
    sections=result['stdout'].split('\x1e\n')
    if len(sections)!=len(sessions)+1 or sections[-1]:
        return list(range(len(sessions)))
    for i,(case,section) in enumerate(zip(sessions,sections[:-1],strict=True)):
        try:
            observed=[strict(line) for line in section.split('\n') if line.strip()]
            if canonical(observed)!=canonical(case['expected']):
                failed.append(i)
        except (ValueError,RecursionError):
            failed.append(i)
    return failed


def probe(store,source,sessions):
    import base64
    blocks=[]
    for case in sessions:
        if not case['commands'] or len(case['commands'])!=len(case['expected']):
            raise ValueError('unqualified black-box case')
        data=b''.join(canonical(command)+b'\n' for command in case['commands'])
        blocks.append(base64.b64encode(data)+b'\n')
    result=execute(store,source,['sh','-c',DRIVER],180,b''.join(blocks),32*1024*1024)
    return result,grade_stream(result,sessions)


def substitute(store,source,overlay):
    files=dict(store.snapshot(source))
    prefix=overlay['directory']+'/'
    files={k:v for k,v in files.items() if not k.startswith(prefix)}
    for name,body in overlay['files'].items():
        files[prefix+name]=store.put(body.encode())
    key=store.save(dict(schema='snapshot/1',files=files))
    store.snapshot(key)
    return key


class Judge:
    def __init__(self,store):
        self.digest=store.put(Path(__file__).read_bytes().replace(b'\r\n',b'\n'))

    def __call__(self,store,source,output,binding,task):
        if self.digest!=task['evaluator']:
            raise ValueError('wrong evaluator revision')
        key=store.load(binding['key'],'answer-key/1')
        hidden=store.load(task['holdout'],'scenarios/1')
        facts={}

        def record(name,passed,details):
            if name in facts:
                raise ValueError('ambiguous judgment')
            facts[name]={'pass':bool(passed),'evidence':store.save(details)}

        for name,passed in answers(store.read(output),key['answers']).items():
            record(name,passed,dict(output=output,key=binding['key'],field=name))
        if hidden['readonly']:
            record('unchanged',source==binding['baseline'],dict(submission=source))
            return facts
        baseline=store.snapshot(binding['baseline'])
        files=store.snapshot(source)
        preserved=all(files.get(p)==v for p,v in baseline.items()
                      if p.endswith('_test.go') or p=='go.mod')
        added=[p for p in files if p.endswith('_test.go') and p not in baseline]
        record('scope',preserved and not any(p.endswith(('go.sum','go.work')) for p in files),
               dict(baseline=binding['baseline'],submission=source))
        go=execute(store,source,['go','test','-json','-count=1','./...'],180,capacity=2097152)
        names=[]
        for line in go['stdout'].splitlines():
            try:
                event=strict(line)
                if isinstance(event,dict) and event.get('Action')=='pass' and event.get('Test'):
                    names.append(event['Test'])
            except (ValueError,RecursionError):
                continue
        passed=go['exit']==0 and not go['reason'] and set(key['tests']).issubset(names)
        record('native',passed,go)
        record('new_test',passed and added and any(n not in key['tests'] and '/' not in n for n in names),
               dict(added=added,passed=names))
        sessions=hidden['sessions']+key.get('sessions',[])
        result,failed=probe(store,source,sessions)
        ref=store.save(result)
        for group in sorted({s['group'] for s in sessions}):
            indices=[i for i,case in enumerate(sessions) if case['group']==group]
            errors=sorted(set(indices)&set(failed))
            record(group,not errors,dict(execution=ref,indices=indices,failures=errors))
        for overlay in hidden['substitutions']:
            replaced=substitute(store,source,overlay)
            result,failed=probe(store,replaced,overlay['sessions'])
            record(overlay['name'],not failed,dict(execution=store.save(result),failed=failed))
        return facts
