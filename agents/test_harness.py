import os,unittest
from korix_adapter.harness import Harness
class HarnessTests(unittest.TestCase):
 def setUp(self):
  root=os.environ.get('KORIX_HARNESS_SOURCE')
  if not root:self.skipTest('exact reviewed upstream harness source required')
  self.h=Harness(root,'attempt-12345678')
 def test_exact_identity_and_scoped_submission(self):
  self.assertEqual(self.h.artifact_id,'attempt-12345678');s=self.h.mitigation_workflow();self.assertIn('single task: MITIGATION',s);self.assertIn('scoped Korix submit',s);self.assertNotIn('/submit',s)
 def test_unknown_not_zero_or_partial_total(self):
  r=self.h.usage([{'call_id':'a','input_tokens':5,'output_tokens':2},{'call_id':'b','input_tokens':None,'output_tokens':0}]);self.assertIsNone(r['client_reported']['input_tokens']);self.assertIsNone(r['client_reported']['total_tokens']);self.assertEqual(r['known_subtotals']['input_tokens'],5);self.assertEqual(r['client_reported']['output_tokens'],2);self.assertIsNone(r['cost_usd'])
 def test_breakdowns_not_double_counted(self):
  r=self.h.usage([{'call_id':'a','input_tokens':10,'output_tokens':5,'cached_input_tokens':4,'reasoning_output_tokens':3}]);self.assertEqual(r['client_reported']['total_tokens'],15)
 def test_invalid_duplicate_cumulative_and_boolean(self):
  for records in [[{'call_id':'a','input_tokens':True}],[{'call_id':'a'},{'call_id':'a'}],[{'call_id':'a','cumulative_tokens':4}],[{'call_id':'a','input_tokens':-1}]]:
   with self.assertRaises(ValueError):self.h.usage(records)
if __name__=='__main__':unittest.main()

class HarnessPackageTests(unittest.TestCase):
 def test_exact_source_copy_license_and_tamper_refusal(self):
  import tempfile,json
  from pathlib import Path
  from korix_adapter.harness_package import prepare
  from korix_adapter.harness import EXPECTED
  source=os.environ.get('KORIX_HARNESS_SOURCE')
  if not source:self.skipTest('exact source required')
  with tempfile.TemporaryDirectory() as temp:
   destination=Path(temp)/'support';prepare(source,destination);h=Harness(destination,'attempt-12345678');self.assertEqual(h.artifact_id,'attempt-12345678');self.assertEqual(set(json.loads((destination/'manifest.json').read_text())['files']),set(EXPECTED))
   self.assertTrue((destination/'LICENSE.txt').is_file())
   with self.assertRaises(ValueError):prepare(source,destination)
   (destination/'clients/harness/stages.py').write_text('tampered')
   with self.assertRaises(ValueError):Harness(destination,'attempt-12345678')
