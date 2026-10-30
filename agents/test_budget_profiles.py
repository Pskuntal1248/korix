import copy,unittest
from korix_adapter.budget_profiles import PROFILES,plan
A={'max_usd':.05,'max_calls':3,'max_tokens':10000,'max_steps':100,'max_seconds':60}
class ProfileTests(unittest.TestCase):
 def test_grounded_family_controls_not_universal_limits(self):
  self.assertEqual(PROFILES['mini_sre']['command_cap'],80);self.assertEqual(PROFILES['mini_sre']['reply_token_cap'],65536);self.assertEqual(PROFILES['stratus']['mitigation_retry_attempts'],10);self.assertEqual(PROFILES['jev']['evaluator_calls'],40);self.assertEqual(len(PROFILES),15)
 def test_profile_never_increases_explicit_aggregate(self):
  before=copy.deepcopy(A);p=plan('mini_sre',A,131072);self.assertEqual(p['aggregate'],A);self.assertEqual(A,before);self.assertFalse(p['can_execute']);self.assertIsNone(p['spending_approval']);self.assertEqual(p['reply_token_cap'],65536)
 def test_unknown_reply_context_and_bad_allowances_refuse(self):
  for family,cap in [('codex',None),('copilot',None)]:
   with self.assertRaises(ValueError):plan(family,A,131072,cap)
  for key,value in [('max_calls',True),('max_tokens',0),('max_usd',float('inf'))]:
   a=dict(A);a[key]=value
   with self.assertRaises(ValueError):plan('mini_sre',a,131072)
  with self.assertRaises(ValueError):plan('mini_sre',A,65536)
if __name__=='__main__':unittest.main()
