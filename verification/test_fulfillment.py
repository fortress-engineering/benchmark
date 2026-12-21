import json
import subprocess
import tempfile
import unittest
from pathlib import Path

from evaluation.acceptance import run
from evaluation.fulfillment import extension_cases, trading_day
from evaluation.model import Ledger


class Fulfillment(unittest.TestCase):
    def test_expiry(self):
        model = Ledger()
        for cmd in list(extension_cases())[-1]:
            state = model.observe(cmd)['State']
        self.assertEqual([e['ID'] for e in state['History'] if e['Action']=='expire'], ['b','c','a'])
        self.assertEqual(state['Products']['X']['Stock'],100)
        self.assertEqual(state['Revenue'],0)
        self.assertNotIn('Holds',state)
        self.assertNotIn('Deadlines',state)

    def test_profiles(self):
        projects = sorted((Path(__file__).resolve().parents[1]/'implementations').glob('*/go.mod'))
        self.assertEqual(len(projects),4)
        population=list(extension_cases())
        self.assertEqual(len(population),68)
        population.append(list(trading_day()))
        with tempfile.TemporaryDirectory() as tmp:
            app=Path(tmp)/'orders.exe'
            for project in projects:
                subprocess.run(['go','build','-o',str(app),'.'],cwd=project.parent,check=True)
                for i,commands in enumerate(population):
                    ledger=Ledger()
                    for step,(command,actual) in enumerate(zip(commands,run(app,commands),strict=True)):
                        expected=ledger.observe(command)
                        self.assertEqual(json.dumps(actual,sort_keys=True),json.dumps(expected,sort_keys=True),
                                         (project.parent.name,i,step,command))
