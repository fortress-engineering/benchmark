import json
import subprocess
import tempfile
import unittest
from pathlib import Path

from evaluation.acceptance import run
from evaluation.model import Ledger
from evaluation.scenarios import base, cases

ROOT = Path(__file__).resolve().parents[1]


class Contract(unittest.TestCase):
    def test_model_anchors(self):
        model = Ledger()
        for command in base(stock=1_000_000):
            result = model.observe(command)
        self.assertEqual(result['State']['Orders']['a']['Total'], 1040)
        self.assertEqual(model.observe(dict(Op='restock', SKU='X', Units=1))['Code'], 'invalid')
        for op in ['pay', 'ship', 'return']:
            state = model.observe(dict(Op=op, ID='a'))['State']
        self.assertEqual(state['Revenue'], 0)
        self.assertEqual([e['Amount'] for e in state['History']], [0, 1040, 0, -1040])
        self.assertEqual(state['Products']['X']['Stock'], 1_000_000)

    def test_core(self):
        scenarios = list(cases())
        self.assertEqual(len(scenarios), 220)
        with tempfile.TemporaryDirectory() as tmp:
            exe = Path(tmp) / 'service.exe'
            modules = sorted((ROOT / 'implementations').glob('*/go.mod'))
            self.assertEqual([m.parent.name for m in modules],
                             ['clean', 'conventional_go', 'domain_driven', 'hexagonal'])
            for module in modules:
                subprocess.run(['go', 'build', '-o', str(exe), '.'], cwd=module.parent, check=True)
                for case, commands in enumerate(scenarios):
                    model = Ledger()
                    actual = run(exe, commands)
                    for step, (command, observation) in enumerate(zip(commands, actual, strict=True)):
                        expected = model.observe(command)
                        self.assertEqual(json.dumps(expected, sort_keys=True),
                                         json.dumps(observation, sort_keys=True),
                                         (module.parent.name, case, step, command))
