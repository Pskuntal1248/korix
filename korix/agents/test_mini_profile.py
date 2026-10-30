import unittest
from korix_adapter.mini_profile import controls
class MiniProfileTests(unittest.TestCase):
 def test_opt_in_real_product_limits_not_test_fixture(self):
  self.assertEqual(controls({})['command_cap'],8)
  env={'KORIX_PRODUCT_PROFILE':'sregym-mini-sre','KORIX_AGENT_MAX_STEPS':'200','KORIX_AGENT_SECONDS':'1800'}
  result=controls(env);self.assertEqual(result,{'command_cap':80,'wrap_up_calls':3,'seconds':1800.,'profile':'sregym-mini-sre'})
  env['KORIX_AGENT_MAX_STEPS']='4';self.assertEqual(controls(env)['command_cap'],4)
 def test_invalid_unmapped_incomplete_bounds_refuse(self):
  for env in [{'KORIX_PRODUCT_PROFILE':'codex'},{'KORIX_PRODUCT_PROFILE':'sregym-mini-sre'},{'KORIX_PRODUCT_PROFILE':'sregym-mini-sre','KORIX_AGENT_MAX_STEPS':'80','KORIX_AGENT_SECONDS':'nan'},{'KORIX_PRODUCT_PROFILE':'sregym-mini-sre','KORIX_AGENT_MAX_STEPS':'80','KORIX_AGENT_SECONDS':'1801'}]:
   with self.assertRaises(ValueError):controls(env)
if __name__=='__main__':unittest.main()

class ModelTimeoutTests(unittest.TestCase):
 def test_source_hard_deadline_not_legacy_socket_30s(self):
  from korix_adapter.mini_profile import model_transport_seconds
  self.assertEqual(model_transport_seconds({}),30.)
  self.assertEqual(model_transport_seconds({'KORIX_PRODUCT_PROFILE':'sregym-mini-sre','KORIX_AGENT_MAX_STEPS':'80','KORIX_AGENT_SECONDS':'1800'}),665.)
  self.assertEqual(model_transport_seconds({'KORIX_PRODUCT_PROFILE':'sregym-mini-sre','KORIX_AGENT_MAX_STEPS':'80','KORIX_AGENT_SECONDS':'5'}),10.)
