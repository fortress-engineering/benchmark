import unittest
from evaluation.accounting import aggregate, charges, duration, summarize, wilson


def usage(name='x', parent=None):
    return dict(request=name, parent=parent, scope='exclusive', input=100, cached=20, writes=10,
                output=20, reasoning=5, tariff=dict(uncached=8,cached=1,writes=10,output=40))


def trial(i, outcome):
    return dict(id=str(i), cell='one', outcome=outcome, requests=[usage()],
                compute_nusd=20,tool_nusd=0,research_nusd=200,elapsed_ms=20,
                spans=[('model',0,10),('verify',5,15)],tools=[
                    dict(action='search', paths_read=['a','b'], bytes=20),
                    dict(action='read',paths_read=['a'],bytes=8)],
                attempts=[dict(accepted=False),dict(accepted=outcome=='success')])


class Accounting(unittest.TestCase):
    def test_usage(self):
        a,b=usage(),usage('y','x')
        result=charges([a,b,a])
        self.assertEqual(result['inference_nusd'],2960)
        self.assertEqual(result['delegated'],1)
        self.assertEqual(result['output'],40)
        self.assertEqual(result['reasoning'],10)
        self.assertEqual(charges([])['input'],0)
        self.assertIsNone(charges([dict(a,cached=None,absence={'cached':'missing'})])['inference_nusd'])
        self.assertEqual(charges([dict(a,billed_nusd=1)])['inference_nusd'],1)
        for bad in [[a,dict(a,output=10)], [dict(a,parent='x')], [b],
                    [dict(a,scope='inclusive')], [dict(a,cached=99)], [dict(a,reasoning=21)]]:
            with self.assertRaises(ValueError):
                charges(bad)

    def test_metrics(self):
        run=summarize(trial(1,'success'))
        self.assertEqual(run['overlapping_ms'],5)
        self.assertEqual(run['unclassified_ms'],5)
        self.assertEqual(run['revisits'],1)
        self.assertEqual(run['retrieved_bytes'],28)
        self.assertEqual(duration(10,[('edit',0,6),('edit',2,10)])['stages_ms']['edit'],10)
        with self.assertRaises(ValueError):
            duration(10,[('edit',2,11)])

    def test_failures(self):
        outcomes=['success','success','incorrect','timeout','regression']
        runs=[summarize(trial(i,o)) for i,o in enumerate(outcomes)]
        runs.append(summarize(dict(trial(5,'infra'),invalidation_evidence='trace')))
        summary=aggregate(runs)
        self.assertEqual(summary['completion'],.4)
        self.assertEqual(summary['first_completion'],0)
        self.assertEqual(summary['per_success_nusd'],3750)
        self.assertEqual(summary['all_attempts_nusd'],10200)
        self.assertIsNone(aggregate(runs[2:])['per_success_nusd'])
        self.assertIsNone(aggregate([runs[-1]])['completion'])
        self.assertAlmostEqual(wilson(5,5)[0],.565517535,places=6)
        self.assertEqual(aggregate(runs)['variability']['input']['sample_sd'],0)
        self.assertIsNone(aggregate([summarize(dict(trial(1,'success'),compute_nusd=None))])
                          ['per_success_nusd'])
        with self.assertRaises(ValueError):
            aggregate(runs+[runs[0]])
