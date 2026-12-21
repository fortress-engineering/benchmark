"""Synthetic unit tests plus opt-in local controls for the sealed edition."""
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

from campaigns.archive import Archive, canonical
from evaluation.acceptance import run
from suite.judge import answers, grade_stream, Judge
from suite.pack import PROFILES, ROOT, read_edition, materialize


class Evaluator(unittest.TestCase):
    def test_answer_discipline(self):
        expected={'a':False,'b':[1,2]}
        self.assertEqual(answers(b'{"a":0,"b":[1,2]}',expected),dict(a=False,b=True))
        for bad in [b'[]',b'{"a":true,"a":false}',b'{"b":[2,1]}',b'{"b":NaN}',b'?']:
            self.assertFalse(any(answers(bad,expected).values()))

    def test_stream_framing(self):
        samples=[dict(expected=[dict(code='ok')]),dict(expected=[dict(code='bad')])]
        output='{"code":"ok"}\n\x1e\n{"code":"bad"}\n\x1e\n'
        result=dict(stdout=output,exit=0,reason=None)
        self.assertEqual(grade_stream(result,samples),[])
        self.assertEqual(grade_stream(dict(result,stdout=output.replace('bad','ok')),samples),[1])
        for bad in [dict(result,exit=1),dict(result,reason='timeout'),
                    dict(result,stdout=output[:-2]),dict(result,stdout=output*2)]:
            self.assertEqual(grade_stream(bad,samples),[0,1])


@unittest.skipUnless(os.environ.get('VERIFY_PRIVATE_EDITION')=='1',
                     'requires operator-controlled synthetic qualification materials')
class Edition(unittest.TestCase):
    def setUp(self):
        private=ROOT/'.private'
        self.commitment=json.loads((ROOT/'suite/commitment.json').read_bytes())
        self.pack=read_edition(private,self.commitment)
        self.store=Archive(private/'store')
        self.profiles,self.tasks,self.bindings=materialize(self.store,self.pack)

    def test_comprehension(self):
        judge=Judge(self.store)
        for profile in PROFILES:
            b=self.bindings[profile]['comprehension']
            key=self.store.load(b['key'],'answer-key/1')['answers']
            snapshot=self.store.snapshot(b['baseline'])
            for field,value in key.items():
                if isinstance(value,str) and value.endswith('.go'):
                    self.assertIn(value,snapshot)
            for response,expected in [(key,True),({},False)]:
                facts=judge(self.store,b['baseline'],self.store.save(response),b,
                            self.tasks['comprehension'])
                self.assertEqual(all(v['pass'] for v in facts.values()),expected)

    def test_fault_detection(self):
        # Execute reviewed reference snapshots only, never arbitrary submissions.
        cases=self.pack['tasks']['diagnostics']['scenarios']['sessions']
        targeted=[c for c in cases if c['group'] in ('repair','retry')]
        self.assertGreaterEqual(len(targeted),2)
        for profile in PROFILES:
            original=self.profiles[profile]['source']
            injected=self.bindings[profile]['diagnostics']['baseline']
            a,b=[self.store.snapshot(key) for key in (original,injected)]
            self.assertEqual(set(a),set(b))
            self.assertEqual(sum(a[f]!=b[f] for f in a),1)
            for source in [original,injected]:
                with tempfile.TemporaryDirectory() as tmp:
                    src=Path(tmp)/'fixture'
                    self.store.snapshot(source,src)
                    exe=Path(tmp)/'app.exe'
                    subprocess.run(['go','build','-o',str(exe),'.'],cwd=src,check=True)
                    failures=[]
                    for case in targeted:
                        observations=run(exe,case['commands'])
                        failures.append(canonical(observations)!=canonical(case['expected']))
                    if source==original:
                        self.assertFalse(any(failures))
                    else:
                        self.assertTrue(any(failures))
                        self.assertFalse(all(failures))

    def test_invalid_registration(self):
        with self.assertRaises(ValueError):
            read_edition(ROOT/'.private',dict(self.commitment,edition='0'*64))
