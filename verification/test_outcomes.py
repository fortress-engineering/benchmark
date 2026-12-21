import unittest
from evaluation.outcomes import changes, detection, evaluate


class Outcomes(unittest.TestCase):
    def test_moves(self):
        def snapshot(files):
            return dict(schema='intrinsic/1', imports={'edges':[]},
                        inventory={p:dict(sha256=value) for p,value in files.items()})
        diff = changes(snapshot({'a':'1','b':'2','c':'2','d.md':'4'}),
                       snapshot({'f':'1','g':'2','d.md':'3'}))
        self.assertEqual(diff['moved'], [['a','f']])
        self.assertEqual(diff['added'], ['g'])
        self.assertEqual(diff['deleted'], ['b','c'])
        self.assertEqual(diff['changed_documents'], ['d.md'])

    def test_repair_without_diagnosis(self):
        rules = {key:dict(required=True, category=key) for key in ['diagnosis','repair']}
        results = {k:{'pass': k=='repair', 'evidence':'trace'} for k in rules}
        observed = evaluate(rules, results, 350, 30)
        self.assertFalse(observed['accepted'])
        self.assertEqual(observed['groups']['repair']['ms_per_pass'], 30)
        self.assertIsNone(observed['groups']['diagnosis']['ms_per_pass'])
        with self.assertRaises(ValueError):
            evaluate(rules, {}, 1, 1)

    def test_detection(self):
        data = detection({'a':True, 'b':True, 'c':False}, ['b','c'])
        self.assertEqual(data['escaped'], ['a'])
        self.assertEqual(data['false_positive_rate'], 1)
        self.assertEqual(data['false_negative_rate'], .5)
