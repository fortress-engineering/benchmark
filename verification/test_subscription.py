import unittest
from execution.subscription import guard, normalized
from execution.provider import ProviderError, post
from execution.runner import validate_limits
from evaluation.accounting import charges
from pathlib import Path
import json


class Subscription(unittest.TestCase):
    def test_admission(self):
        account=dict(type='chatgpt',planType='promax')
        limits=dict(planType='promax',limitId='codex',primary=dict(usedPercent=23),
            credits=dict(hasCredits=False,unlimited=False,balance='0'),spendControlReached=False)
        guard(account,limits)
        for x in [dict(primary={'usedPercent':95}),dict(credits=None),
                  dict(credits=dict(hasCredits=True,balance='1',unlimited=False)),
                  dict(rateLimitReachedType='limit'),dict(spendControlReached=True)]:
            with self.assertRaises(ProviderError):
                guard(account,dict(limits,**x))
        with self.assertRaises(ProviderError):
            guard(dict(account,type='apiKey'),limits)
        with self.assertRaises(PermissionError):
            post()

    def test_usage(self):
        v=dict(inputTokens=100,cachedInputTokens=50,outputTokens=20,reasoningOutputTokens=3)
        w={k:x*3 for k,x in v.items()}
        rows=[normalized(v,{},'a','model',{})[1],normalized(w,v,'b','model',{})[1]]
        cost=charges(rows)
        self.assertIsNone(cost['inference_nusd'])
        self.assertIsNone(cost['writes'])
        self.assertEqual((cost['input'],cost['cached'],cost['output'],cost['reasoning']),(300,150,60,9))
        with self.assertRaises(ProviderError):
            normalized(v,w,'c','model',{})

    def test_time(self):
        data=json.loads((Path(__file__).resolve().parents[1]/'campaigns/settings.json').read_bytes())
        validate_limits(data['resources'])
        data['resources']['by_task_ms']['modification']+=1
        with self.assertRaises(ValueError):
            validate_limits(data['resources'])
