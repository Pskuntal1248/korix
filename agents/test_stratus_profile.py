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

class ReferenceBudgetTests(unittest.TestCase):
 def test_actual_pinned_configs_and_product_default_not_smoke_timeout(self):
  from pathlib import Path
  from korix_adapter.stratus import budget_config
  source=Path(__file__).parent/'upstream_sregym'
  self.assertEqual(budget_config(source),{'diagnosis_steps':20,'mitigation_steps':20,'rollback_steps':20,'mitigation_retry_attempts':10,'retry_mode':'validate'})
  self.assertEqual(controls({'KORIX_PRODUCT_PROFILE':'sregym-stratus','KORIX_AGENT_MAX_STEPS':'100','KORIX_AGENT_SECONDS':'1800'})['seconds'],1800)
 def test_config_tampering_never_selects_new_product_allowance(self):
  import tempfile,shutil
  from pathlib import Path
  from korix_adapter.stratus import budget_config,BUDGET_CONFIGS
  with tempfile.TemporaryDirectory() as d:
   for rel in BUDGET_CONFIGS:
    p=Path(d)/rel;p.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(Path(__file__).parent/'upstream_sregym'/rel,p)
   p.write_text(p.read_text().replace('max_step: 20','max_step: 200'))
   with self.assertRaises(ValueError):budget_config(d)
