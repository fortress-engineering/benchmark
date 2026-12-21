import unittest
from evaluation.architecture import decisions, convergence, review


class Architecture(unittest.TestCase):
    def test_entropy(self):
        x = decisions(['A','A','A','A','B',None], ['A','B'])
        self.assertAlmostEqual(x['normalized'], .72192809489)
        self.assertEqual(x['agreement'], .6)
        self.assertEqual(x['pairs'], 10)
        self.assertEqual(x['missing'], 1)
        self.assertIsNone(decisions(['a'], None)['entropy_bits'])
        self.assertIsNone(decisions(['a'], None)['agreement'])
        self.assertEqual(decisions(list('abcde'), None)['agreement'], 0)
        with self.assertRaises(ValueError):
            decisions(['X'], ['Y'])

    def test_stages(self):
        def snapshot(raw, value, accepted):
            return dict(accepted=accepted, adherent=True,
                        decisions={'owner':dict(raw=raw, value=value, reviewer='R', evidence='E')},
                        edges=[['entry', 'calls', value]])
        first = snapshot('a', 'sales', True)
        x = [dict(id='1', cell='C', first=first, final=first),
             dict(id='2', cell='C', first=snapshot('b','inventory',False),
                  final=snapshot('s', 'sales', True)),
             dict(id='3', cell='C', first=None, final=None)]
        groups = convergence(x, {'owner': None})['groups']
        self.assertEqual(groups['first/all']['median_jaccard'], 0)
        self.assertEqual(groups['final/all']['median_jaccard'], 1)
        self.assertEqual(groups['final/all']['missing_snapshots'], ['3'])
        self.assertEqual(groups['final/all']['decisions']['owner']['entropy_bits'], 0)
        self.assertIsNone(groups['first/accepted']['decisions']['owner']['agreement'])
        x[-1]['cell']='other'
        with self.assertRaises(ValueError):
            convergence(x, {'owner':None})

    def test_review(self):
        def row(key, **kwargs):
            return dict(id=key, evidence='trace', reviewer='R', **kwargs)
        claims = [row(i,owners=owners,references=['doc'] if i<2 else [])
                  for i,owners in enumerate([['a'],['a'],['b'],[],['a','b']])]
        result = review(claims, [(0,1),(0,2),(1,4)],
                        [row(1,status='unknown'),row(2,status='stale')],
                        [row(i,status=s) for i,s in enumerate(['killed','survived','equivalent'])])
        self.assertEqual(result['kill_rate'], .5)
        self.assertEqual(result['competing'], [4])
        self.assertEqual(result['orphaned'], [3])
        self.assertEqual(result['cross_owner'], .5)
        self.assertEqual(result['cohesion'], 1)
        self.assertEqual(result['doc_coverage'], .4)
        self.assertEqual(result['doc_accuracy'], 0)
