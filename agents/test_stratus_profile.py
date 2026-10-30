import unittest
from korix_adapter.stratus_profile import controls
class StratusProfileTests(unittest.TestCase):
 def test_explicit_profile_and_no_aggregate_growth(self):
  self.assertEqual(controls({})['steps'],20)
  env={'KORIX_PRODUCT_PROFILE':'sregym-stratus','KORIX_AGENT_MAX_STEPS':'100','KORIX_AGENT_SECONDS':'1800'}
  self.assertEqual(controls(env,64,1800),{'steps':20,'seconds':1800,'profile':'sregym-stratus'})
  env['KORIX_AGENT_MAX_STEPS']='3';env['KORIX_AGENT_SECONDS']='10';self.assertEqual(controls(env,8,290)['steps'],3);self.assertEqual(controls(env,8,290)['seconds'],10)
 def test_unmapped_invalid_or_incomplete_refuse(self):
  for env in [{'KORIX_PRODUCT_PROFILE':'mini-sre'},{'KORIX_PRODUCT_PROFILE':'sregym-stratus'},{'KORIX_PRODUCT_PROFILE':'sregym-stratus','KORIX_AGENT_MAX_STEPS':'20','KORIX_AGENT_SECONDS':'nan'}]:
   with self.assertRaises(ValueError):controls(env)
if __name__=='__main__':unittest.main()
