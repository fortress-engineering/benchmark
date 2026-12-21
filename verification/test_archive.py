"""No evaluator secrets, live models or competitor sources used here."""
import json
import shutil
import unittest
from copy import deepcopy
from datetime import datetime, timedelta, timezone
from publication.research import product, export, comparison, eligible
from pathlib import Path
from tempfile import TemporaryDirectory

from campaigns.archive import Archive, fingerprint
from campaigns.plans import (COMMON, freeze, inspect_plan, requalify, schedule,
                             verify_definition)
from campaigns.history import correct, expected, receipt, report, seal, verify_seal
from verification.test_accounting import trial


class ArchiveTests(unittest.TestCase):
    def setUp(self):
        temp = TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.store = s = Archive(self.root/'private')
        source = self.root/'src'
        source.mkdir()
        (source/'example.txt').write_text('synthetic')
        self.snapshot = s.capture(source)
        self.log = s.put(b'concealed observation, never publish')
        self.rubric = s.save(dict(schema='rubric/1',
                                  criteria={'refund':dict(category='repair',required=True)}))
        self.definition = dict(schema='definition/1',kind='synthetic',
            common={name:s.put(name.encode()) for name in COMMON},
            profiles={p:dict(source=self.snapshot,definition=s.put(p.encode()),
                             tooling=self.log,guidance=self.log) for p in ('red','blue')},
            tasks={t:dict(prompt=s.put(t.encode()), evaluator=self.log, rubric=self.rubric,
                          holdout=self.log) for t in ('development','diagnostics')},
            bindings={p:{t:dict(baseline=self.snapshot,key=self.log)
                         for t in ('development','diagnostics')} for p in ('red','blue')},
            limits={'repetitions':2,'replacements':1})
        self.key = freeze(s,self.definition,fingerprint('seed'))
        self.plan,_ = inspect_plan(s,self.key)

    def example(self,index, outcome='success', replacement=0):
        inputs = expected(self.key,self.plan,self.definition,index,replacement)
        run = trial(index,outcome)
        run.update(schema='observation/1',id=fingerprint(inputs),cell=inputs['cell'],
                   inputs=inputs,transcript=self.log,process_log=self.log,provider_log=self.log)
        run['requests'][0]['request'] = run['id']
        if outcome=='infra':
            run.update(invalidation_evidence=self.log,attempts=[])
        for item in run['attempts']:
            verdict = self.store.save(dict(schema='judgment/1',run=run['id'],source=self.snapshot,
                evaluator=self.log, output=self.log, observations={'refund':{
                    'pass':item['accepted'],'evidence':self.log}}))
            item.update(source=self.snapshot,output=self.log,verdict=verdict)
        return run

    def complete(self):
        for index in range(8):
            outcome = 'success' if index<4 else 'timeout'
            if index==0:
                receipt(self.store,self.key,0,0,self.example(0,'infra'))
                receipt(self.store,self.key,0,1,self.example(0,outcome,1))
            else:
                receipt(self.store,self.key,index,0,self.example(index,outcome))
        return seal(self.store,self.key)

    def test_snapshot(self):
        dest = self.root/'restored'
        self.store.snapshot(self.snapshot,dest)
        self.assertEqual(self.store.capture(dest),self.snapshot)
        with self.assertRaises(ValueError):
            self.store.snapshot(self.store.save(dict(schema='snapshot/1',files={'../escape':self.log})))
        with self.assertRaises(ValueError):
            self.store.snapshot(self.store.save(dict(schema='snapshot/1',files={'a:b':self.log})))
        with self.assertRaises(FileExistsError):
            self.store.snapshot(self.snapshot,dest)

    def test_reproduction(self):
        key = self.complete()
        data = report(self.store,key)
        self.assertEqual(len(data['rows']),9)
        self.assertTrue(data['complete'])
        self.assertNotIn('concealed observation',json.dumps(data))
        self.assertEqual([c['completion'] for c in data['cells']],[.5]*4)
        self.assertEqual(sum(c['all_attempts_nusd'] for c in data['cells']),9*1700)
        backup = Archive(shutil.copytree(self.store.root,self.root/'backup'))
        self.assertEqual(report(backup,key),data)
        self.assertEqual(seal(backup,self.key),key)
        backup.path(self.log).write_bytes(b'changed')
        with self.assertRaisesRegex(ValueError,'content mismatch'):
            report(backup,key)
        backup.path(self.log).unlink()
        with self.assertRaises(FileNotFoundError):
            report(backup,key)

    def test_population(self):
        s = self.store
        with self.assertRaises(FileNotFoundError):
            seal(s,self.key)
        row = self.example(0,'timeout')
        receipt(s,self.key,0,0,row)
        with self.assertRaisesRegex(ValueError,'replace immutable'):
            receipt(s,self.key,0,0,self.example(0))
        with self.assertRaisesRegex(ValueError,'cannot be replaced'):
            receipt(s,self.key,0,1,self.example(0,replacement=1))
        with self.assertRaises(ValueError):
            receipt(s,self.key,1,0,row)
        for index in range(1,8):
            run = self.example(index)
            if index==3:
                run['requests']=row['requests']
            receipt(s,self.key,index,0,run)
        with self.assertRaisesRegex(ValueError,'multiple runs'):
            seal(s,self.key)

    def test_substitution(self):
        row = self.example(0)
        row['attempts'][0]['accepted']=True
        with self.assertRaisesRegex(ValueError,'acceptance contradiction'):
            receipt(self.store,self.key,0,0,row)
        row = self.example(0)
        row['attempts'][0]['output']=self.rubric
        with self.assertRaisesRegex(ValueError,'substituted judgment'):
            receipt(self.store,self.key,0,0,row)
        row = self.example(0)
        row['inputs']['model']=self.log
        with self.assertRaisesRegex(ValueError,'stale observation'):
            receipt(self.store,self.key,0,0,row)

    def test_corrections(self):
        key = self.complete()
        with self.assertRaisesRegex(ValueError,'circular'):
            correct(self.store,key,'self',self.log,key)
        note = correct(self.store,key,'withdrawn',self.log)
        self.assertEqual(report(self.store,key)['correction'],note)
        with self.assertRaisesRegex(ValueError,'immutable'):
            correct(self.store,key,'change',self.log)
        self.assertEqual(len(verify_seal(self.store,key)[2]),9)

    def test_publication(self):
        old = self.complete()
        data = product(self.store, old)
        root = self.root/'reports'
        path = export(self.store,old,root)
        self.assertEqual(path.parent.name,fingerprint(data))
        self.assertEqual(json.loads(path.read_bytes()),data)
        self.assertNotIn('concealed observation',path.read_text())
        with self.assertRaises(ValueError):
            export(self.store,old,self.store.root/'out')
        self.key = freeze(self.store,self.definition,fingerprint('second'))
        self.plan,_ = inspect_plan(self.store,self.key)
        current = self.complete()
        now = datetime.now(timezone.utc)
        review = dict(schema='continuity/1', baseline=old, target=self.key,
                      identity=self.log, sentinels=self.log, controls=self.log,
                      exposure_review=self.log, exposed=['diagnostics'], reviewer='independent',
                      verified=True, reviewed=now.isoformat(),
                      expires=(now+timedelta(days=1)).isoformat())
        key = self.store.save(review)
        matrix = comparison(self.store,old,current,key)
        self.assertEqual(len(matrix['pairs']),4)
        self.assertEqual({c['task'] for c in matrix['pairs']},{'development'})
        self.assertTrue(all(c['measures']['completion']['delta']==0 for c in matrix['pairs']))
        with self.assertRaisesRegex(ValueError,'stale'):
            eligible(self.store,old,self.key,key,at=now+timedelta(days=2))
        with self.assertRaisesRegex(ValueError,'no comparable'):
            comparison(self.store,old,current,self.store.save(dict(review,verified=False)))
        correct(self.store,old,'invalid',self.log,current)
        self.assertEqual(product(self.store,old)['successor'],current)
        with self.assertRaisesRegex(ValueError,'no comparable'):
            comparison(self.store,old,current,key)

    def test_reused_invocations(self):
        first = self.complete()
        prior = self.example(2)['requests']
        self.key = freeze(self.store,self.definition,fingerprint('repeat'))
        self.plan,_ = inspect_plan(self.store,self.key)
        for i in range(8):
            row = self.example(i)
            if i==2:
                row['requests']=prior
            receipt(self.store,self.key,i,0,row)
        second = seal(self.store,self.key)
        with self.assertRaisesRegex(ValueError,'share model invocations'):
            comparison(self.store,first,second,self.log)

    def test_compatibility(self):
        a = self.definition
        def eligible(b, status='verified', exposed=()):
            return sum(row['reuse'] for row in requalify(a,b,model_status=status,exposed=exposed))
        self.assertEqual(eligible(a),4)
        self.assertEqual(eligible(a,'unknown'),0)
        self.assertEqual(eligible(a,exposed={'diagnostics'}),2)
        b = deepcopy(a)
        b['profiles']['red']['guidance']=self.rubric
        self.assertEqual(eligible(b),2)
        b['bindings']['blue']['diagnostics']['key']=self.rubric
        self.assertEqual(eligible(b),1)
        b['common']['model']=self.log
        self.assertEqual(eligible(b),0)
        b['kind']='competitor'
        with self.assertRaises(ValueError):
            verify_definition(self.store,b)
        self.assertEqual(self.plan['slots'],schedule(a,self.plan['seed']))
