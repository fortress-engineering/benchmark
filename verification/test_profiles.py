"""Static conformance probes for the reviewed reference profile boundaries."""
import json
import subprocess
import unittest
from pathlib import Path

ROOT=Path(__file__).resolve().parents[1]/'implementations'
BOUNDARIES={
    'clean':{'entity':set(),'usecase':{'entity'},'adapter':{'entity','usecase'},
             '.':{'adapter','usecase'}},
    'domain_driven':{'sales':set(),'warehouse':set(),'notifications':set(),
                     'commerce':{'sales','warehouse','notifications'},'.':{'commerce'}},
    'hexagonal':{'core':set(),'stream':{'core'},'memory':{'core'},
                 '.':{'stream','memory','core'}},
    'conventional_go':{'shop':set(),'.':{'shop'}},
}


def local(path):
    return '.' if path=='orders' else path.removeprefix('orders/internal/')


class Boundaries(unittest.TestCase):
    def test_packages(self):
        for name,expected in BOUNDARIES.items():
            with self.subTest(profile=name):
                root=ROOT/name
                raw=subprocess.check_output(['go','list','-json=ImportPath,Imports,Standard',
                                             '-deps','./...'],cwd=root,text=True)
                observed={}
                while raw.strip():
                    data=raw.lstrip()
                    pkg,end=json.JSONDecoder().raw_decode(data)
                    raw=data[end:]
                    if pkg.get('Standard'):
                        continue
                    observed[local(pkg['ImportPath'])]={local(dep) for dep in pkg.get('Imports',[])
                                                       if dep.startswith('orders/')}
                self.assertEqual(observed,expected)

    def test_public_verification(self):
        for name in BOUNDARIES:
            with self.subTest(profile=name):
                root=ROOT/name
                subprocess.run(['go','vet','./...'],check=True,cwd=root)
                result=subprocess.check_output(['go','test','-json','-count=1','./...'],cwd=root,text=True)
                events=[json.loads(line) for line in result.splitlines()]
                passed={e.get('Test') for e in events if e['Action']=='pass' and e.get('Test')}
                self.assertTrue({'TestOrderIsolation','TestDeadlineAndReprice',
                                 'TestHoldAndDelivery','TestRefundOnce'}<=passed)
