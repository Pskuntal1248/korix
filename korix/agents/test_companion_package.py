import hashlib,json,tempfile,unittest
from pathlib import Path
from korix_adapter.companion_package import prepare
class CompanionPackageTests(unittest.TestCase):
 def test_actual_pinned_source_and_all_module_hashes_no_runtime(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);out=prepare(Path(__file__).parent/'upstream_sregym',root/'stack');m=json.loads((out/'manifest.json').read_text())
   self.assertFalse(m['vendor_runtime_verified']);self.assertEqual(len(m['companions']),4)
   for rel,sha in m['files'].items():self.assertEqual(hashlib.sha256((out/rel).read_bytes()).hexdigest(),sha)
   self.assertFalse(list(out.rglob('__pycache__')));self.assertTrue((out/'upstream/LICENSE.txt').is_file())
   for module in ['jev_mcp.py','radar_mcp.py','stratus_oracle_mcp.py','rollback_mcp.py','companion_config.py']:self.assertTrue((out/'korix_adapter'/module).is_file())
   with self.assertRaises(ValueError):prepare(Path(__file__).parent/'upstream_sregym',out)
   with self.assertRaises(ValueError):prepare(root,root/'bad')
   self.assertFalse((root/'bad').exists())
