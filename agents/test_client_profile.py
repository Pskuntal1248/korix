import unittest
from korix_adapter.client_profile import controls,launch_args
class ClientProfileTests(unittest.TestCase):
 def test_all_local_cli_mappings_bound_exact_deadline_and_cap(self):
  entry=['python3','-m','supervisor','--timeout','300','--opencode-max-tokens','1024','--','client','--timeout','290']
  for family in ['codex','copilot','geminicli','opencode']:
   env={'KORIX_PRODUCT_PROFILE':'sregym-'+family,'KORIX_AGENT_SECONDS':'1800','KORIX_AGENT_MAX_STEPS':'80','KORIX_MODEL_MAX_TOKENS':'4096'}
   args=launch_args(entry,env,family);self.assertEqual(args[4],'1800.0');self.assertEqual(args[-1],'1800.0');self.assertEqual(args[6],'4096');self.assertEqual(entry[4],'300')
 def test_legacy_and_invalid_do_not_silently_raise_controls(self):
  self.assertEqual(controls({},'codex')['client_seconds'],290)
  for env in [{'KORIX_PRODUCT_PROFILE':'sregym-cursor'},{'KORIX_PRODUCT_PROFILE':'sregym-codex','KORIX_AGENT_SECONDS':'nan','KORIX_AGENT_MAX_STEPS':'80'},{'KORIX_PRODUCT_PROFILE':'sregym-codex','KORIX_AGENT_SECONDS':'1801','KORIX_AGENT_MAX_STEPS':'80'}]:
   with self.assertRaises(ValueError):controls(env,'codex')
