"""Local synthetic controllers only. No competitor execution and no paid requests."""
import json
import tempfile
import unittest
from pathlib import Path

from campaigns.archive import Archive, fingerprint
from campaigns.history import report
from campaigns.operator import subset
from campaigns.plans import freeze, inspect_plan
from campaigns.registration import configure, preview
from campaigns.scheduler import pending, dispatch, admission
from execution.provider import ProviderError
from execution.worker import IMAGE
from suite.calibration import qualify
from suite.judge import Judge
from verification.test_rehearsal import Script


class Schedule(unittest.TestCase):
    def setUp(self):
        tmp=tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.store=Archive(Path(tmp.name)/'synthetic')
        self.neutral=configure(self.store,'calibration','low',None,host={'image':IMAGE})
        self.fixture=dict(self.neutral,kind='synthetic')
        self.judge=Judge(self.store)

    def test_neutral_gate(self):
        self.assertEqual(preview(self.store,self.neutral)['slots'],6)
        self.assertEqual(preview(self.store,self.neutral)['planned_inference_cap_usd'],90)
        with self.assertRaises(ValueError):
            subset(self.neutral,['studio'],None)
        admission(self.store,self.neutral,None)
        with self.assertRaises(ValueError):
            admission(self.store,dict(self.neutral,kind='competitor'),None)
        medium=configure(self.store,'calibration','medium',None,host={'image':IMAGE})
        with self.assertRaises(ValueError):
            admission(self.store,medium,None)
        rows=[dict(valid=True,profile=p,task=t,accepted=True)
              for p in self.fixture['profiles'] for t in self.fixture['tasks']]
        rows[0]['accepted']=False
        self.assertTrue(qualify(rows))
        rows[1]['accepted']=False
        self.assertFalse(qualify(rows))
        with self.assertRaises(ValueError):
            qualify(rows[1:])

    def test_interruption(self):
        key=freeze(self.store,self.fixture,fingerprint('simulation'))
        plan,d=inspect_plan(self.store,key)
        from campaigns.history import expected
        spec=expected(key,plan,d,0,0)
        self.store.pin('start',fingerprint(spec),self.store.save(spec))
        with self.assertRaisesRegex(ValueError,'without receipt'):
            list(pending(self.store,key,plan,d))

    def test_replacement(self):
        smaller=dict(self.fixture,tasks={'comprehension':self.fixture['tasks']['comprehension']},
                     bindings={p:{'comprehension':b['comprehension']}
                               for p,b in self.fixture['bindings'].items()})
        key=freeze(self.store,smaller,fingerprint('failure'))
        def fail(payload,timeout):
            raise ProviderError('simulated outage')
        result=dispatch(self.store,key,self.judge,fail,maximum=2,allowance=30*10**9)
        self.assertEqual(result['state'],'review')
        wait=dispatch(self.store,key,self.judge,fail,maximum=1,allowance=15*10**9)
        self.assertEqual(wait['receipts'],[])
        self.assertEqual(wait['invalid'],result['invalid'])
        script=Script([dict(action='finish',answer='{}')]*2)
        def fixture(payload,timeout):
            response=script(payload,timeout)
            return dict(response,model=payload['model'])
        done=dispatch(self.store,key,self.judge,fixture,maximum=2,allowance=30*10**9,
                      replacement_for=wait['invalid'])
        data=report(self.store,done['seal'])
        self.assertEqual(len(data['rows']),3)
        self.assertEqual(sum(row['valid'] for row in data['rows']),2)
        self.assertFalse(any(row['accepted'] for row in data['rows']))

    def test_synthetic_pipeline(self):
        key=freeze(self.store,self.fixture,fingerprint('neutral-copy'))
        plan,d=inspect_plan(self.store,key)
        steps=[]
        for slot in plan['slots']:
            name,task=slot['profile'],slot['task']
            binding=d['bindings'][name][task]
            answers=self.store.load(binding['key'],'answer-key/1')['answers']
            if task!='comprehension':
                if task=='diagnostics':
                    steps.append(dict(action='replace',path='policy/charge.go',
                                      old='units > ',text='units >= '))
                else:
                    steps.append(dict(action='replace',path='policy/charge.go',old='switch op {',
                                 text='if op=="pair"{return Calculate("charge", units/2)+Calculate("charge",units-units/2)}; switch op {'))
                steps.append(dict(action='write',path='policy/edge_test.go',
                              text='package policy\nimport "testing"\nfunc TestEdge(t *testing.T){if Calculate("charge",-1)!=-1{t.Fatal()}}'))
            steps.append(dict(action='finish',answer=json.dumps(answers)))
        script=Script(steps)
        def fixture(payload,timeout):
            return dict(script(payload,timeout),model=payload['model'])
        block=dispatch(self.store,key,self.judge,fixture,maximum=6,allowance=14*10**9)
        self.assertEqual(block['receipts'],[])
        first=dispatch(self.store,key,self.judge,fixture,maximum=2,allowance=30*10**9)
        self.assertEqual(first['next_slot'],2)
        final=dispatch(self.store,key,self.judge,fixture,maximum=4,allowance=60*10**9)
        self.assertEqual(final['state'],'sealed')
        result=report(self.store,final['seal'])
        self.assertEqual(result['kind'],'synthetic')
        self.assertTrue(qualify(result['rows']))
        self.assertTrue(all(row['accepted'] for row in result['rows']))
        duplicate=dispatch(self.store,key,self.judge,fixture,maximum=1,allowance=15*10**9)
        self.assertEqual(duplicate['receipts'],[])
        self.assertEqual(duplicate['seal'],final['seal'])


    def test_selective_dataset(self):
        from copy import deepcopy
        from campaigns.plans import requalify
        from campaigns.operator import manifest
        self.assertIsNotNone(manifest(self.store,'competitor'))
        common=self.fixture['common']
        protocol=json.loads(self.store.read(common['protocol']))
        self.assertNotIn('suite/commitment.json',protocol)
        changed=deepcopy(self.fixture)
        changed['tasks']['diagnostics']['holdout']=self.store.save('new cases')
        result=requalify(self.fixture,changed,model_status='verified')
        self.assertEqual([r['reuse'] for r in result],[r['task']!='diagnostics' for r in result])
