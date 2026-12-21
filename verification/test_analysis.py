import unittest
from copy import deepcopy
from publication.analysis import analyze, adjudicate, baseline
from verification import test_archive


class Analysis(unittest.TestCase):
    def test_blind_review(self):
        fixture=test_archive.ArchiveTests()
        fixture.setUp()
        self.addCleanup(fixture.doCleanups)
        s=fixture.store
        self.assertEqual(len(baseline(s,fixture.key,None)['profiles']),2)
        seal=fixture.complete()
        data=analyze(s,seal,None)
        sheet=deepcopy(data['template'])
        self.assertEqual(len(sheet['sheets']),8)
        self.assertIsNone(data['correction'])
        with self.assertRaises(ValueError):
            adjudicate(data,sheet)
        for record in sheet['sheets'].values():
            record.update(adherent=True,reviewer='A',evidence='trace')
            record['decisions']['owner']=dict(value='policy',raw='rule',evidence='file:4',reviewer='B')
        result=adjudicate(data,sheet)
        self.assertEqual(len(result),4)
        for cell in result.values():
            groups=cell['groups']
            self.assertEqual(groups['first/accepted']['included'],[])
            self.assertEqual(len(groups['final/accepted']['included']),1)
            self.assertEqual(groups['final/all']['decisions']['owner']['agreement'],1)
        record['edges']=[['policy','invented','entry']]
        with self.assertRaises(ValueError):
            adjudicate(data,sheet)
        sheet['sheets'].popitem()
        with self.assertRaises(ValueError):
            adjudicate(data,sheet)
