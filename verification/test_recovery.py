import unittest
from unittest.mock import patch
from recovery.extension import joined,eligibility


class ExtensionTests(unittest.TestCase):
    def test_reject_non_competitor(self):
        with patch('recovery.extension.inspect_plan',return_value=({},dict(kind='synthetic'))):
            with self.assertRaises(ValueError):
                eligibility(None,'original',0)

    def test_duplicate_and_short_population(self):
        with patch('recovery.extension.inspect_plan',return_value=({'slots':[{}]},{})), \
             patch('recovery.extension.verify_seal',return_value=({'plan':'p'},{},[])):
            with self.assertRaisesRegex(ValueError,'duplicate extension'):
                joined(None,'seal',['a','a'])
            with self.assertRaisesRegex(ValueError,'incomplete'):
                joined(None,'seal',[])
