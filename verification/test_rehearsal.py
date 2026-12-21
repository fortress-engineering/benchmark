"""End-to-end rehearsal with artificial source and simulated Responses messages."""
import json
import tempfile
import unittest
from pathlib import Path

from campaigns.archive import Archive, fingerprint
from campaigns.plans import COMMON, freeze
from campaigns.history import seal, report, audit_run
from execution.runner import execute_slot, harness_digest
from execution.sandbox import execute
from execution.workspace import Workspace, COMMANDS
from execution.provider import post
from execution.worker import IMAGE


class Script:
    def __init__(self,steps):
        self.steps=iter(steps)
        self.count=0

    def __call__(self,payload,timeout):
        if 'secret-key' in str(payload) or 'hidden-case' in str(payload):
            raise AssertionError('private input offered to agent')
        self.count+=1
        return dict(id=f'call-{self.count}', status='completed', model='fixture',
                    usage=dict(input_tokens=100, output_tokens=20,
                               input_tokens_details=dict(cached_tokens=10,cache_write_tokens=0),
                               output_tokens_details=dict(reasoning_tokens=5)),
                    output=[dict(type='reasoning',content='excluded-private-item'),
                            dict(type='message',content=[dict(type='output_text',
                                                             text=json.dumps(next(self.steps)))])])


class SyntheticJudge:
    def __init__(self,store):
        self.digest=store.put(b'fixture-run-v1')

    def __call__(self,store,source,output,binding,task):
        result=execute(store,source,['go','run','.'],120)
        passed=result['exit']==0 and result['stdout']=='42\n'
        return {'answer':{'pass':passed,'evidence':store.save(result)}}


class Rehearsal(unittest.TestCase):
    def setUp(self):
        temp=tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root=Path(temp.name)
        s=self.store=Archive(root/'evidence')
        src=root/'source'
        src.mkdir()
        (src/'go.mod').write_bytes(b'module demo\n\ngo 1.22\n')
        (src/'main.go').write_bytes(b'package main\nimport "fmt"\nfunc main(){fmt.Println(41)}\n')
        self.source=s.capture(src)
        self.judge=SyntheticJudge(s)
        marker=s.put(b'synthetic fixture')
        private=s.put(b'secret-key')
        common={k:marker for k in COMMON}
        limits=dict(turns=10,elapsed_ms=180000,command_ms=90000,per_output=1024,
                    input=100000,output=10000,inference_nusd=10**9,
                    allocation_nusd_per_ms=1,submission_limit=3)
        common.update(harness=s.save(harness_digest()),environment=s.save(dict(image=IMAGE)),
                      tools=s.save(COMMANDS),model=s.save('fixture'),effort=s.save('low'),
                      resources=s.save(limits), tariff=s.save(dict(
                          uncached=8,cached=1,writes=10,output=40)))
        profile=dict(source=self.source,definition=marker,tooling=s.save({}),guidance=marker)
        rubric=s.save(dict(schema='rubric/1',criteria={
            'answer':dict(category='behavior',required=True)}))
        task=dict(prompt=s.put(b'Print 42'),evaluator=self.judge.digest,rubric=rubric,
                  holdout=s.put(b'hidden-case'))
        self.definition=dict(schema='definition/1',kind='synthetic',common=common,
                        profiles=dict(example=profile),tasks=dict(development=task),
                        bindings=dict(example=dict(development=dict(baseline=self.source,key=private))),
                        limits=dict(repetitions=1,replacements=0))
        self.key=freeze(s,self.definition,fingerprint('synthetic'))

    def run_script(self,steps):
        execute_slot(self.store,self.key,0,0,self.judge,Script(steps))
        return report(self.store,seal(self.store,self.key))['rows'][0]

    def test_replay(self):
        result=self.run_script([
            dict(action='list'),dict(action='read',path='main.go'),
            dict(action='search',text='Println'),dict(action='submit',answer='first'),
            dict(action='replace',path='main.go',old='41',text='42'),
            dict(action='diff'),dict(action='build'),dict(action='finish',answer='second')])
        self.assertEqual(result['outcome'],'success')
        self.assertFalse(result['first_accepted'])
        self.assertEqual(result['worker_calls'],1)
        self.assertGreater(result['worker_cpu_ns'],0)
        self.assertEqual(result['corrections'],1)
        self.assertEqual(result['invocations'],8)
        self.assertEqual(result['inference_nusd'],8*1530)
        self.assertEqual(result['distinct_paths'],1)
        self.assertEqual(result['revisits'],1)
        self.assertEqual(result['tools'],6)
        record=self.store.load(result['evidence'],'receipt/1')
        run=self.store.load(record['observation'],'observation/1')
        self.assertEqual(json.loads(self.store.read(run['process_log']))[0]['exit'],0)
        self.assertNotIn(b'excluded-private-item',self.store.read(run['provider_log']))
        self.assertNotIn(b'hidden-case',self.store.read(run['transcript']))
        self.assertIn('41',Workspace(self.store,self.source).text('main.go'))
        with self.assertRaisesRegex(ValueError,'immutable'):
            self.run_script([])

    def test_edits(self):
        ws=Workspace(self.store,self.source)
        for path in ['../x','/root','a:b','a\\b','.git/HEAD','aux','main.go/x']:
            self.assertIn('input error',ws.call(dict(action='write',path=path,text='test'),1))
            self.assertEqual(ws.source,self.source)
        self.assertEqual(ws.call(dict(action='move',path='main.go',destination='x.go'),1),'saved')
        self.assertEqual(ws.call(dict(action='delete',path='x.go'),1),'saved')
        ws=Workspace(self.store,self.source,readonly=True)
        self.assertIn('read-only',ws.call(dict(action='delete',path='main.go'),1))

    def test_live_rejected(self):
        with self.assertRaises(PermissionError):
            execute_slot(self.store,self.key,0,0,self.judge,post)

    def test_budget(self):
        result=self.run_script([dict(action='list')]*10)
        self.assertEqual(result['outcome'],'timeout')
        self.assertEqual(result['invocations'],10)
        ref=self.store.load(result['evidence'],'receipt/1')
        run=self.store.load(ref['observation'],'observation/1')
        run['requests'][0]['input']+=1
        with self.assertRaisesRegex(ValueError,'ledger mismatch'):
            audit_run(self.store,run,run['inputs'],self.definition,dict(task='development'))
        self.assertFalse(result['accepted'])
