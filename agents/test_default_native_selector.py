import json,pathlib,subprocess,sys,tempfile,unittest
class DefaultSelectorTests(unittest.TestCase):
 def test_default_refuses_basegraph_substitution(self):
  with tempfile.TemporaryDirectory() as d:
   p=pathlib.Path(d)/'config.json';p.write_text('{}')
   r=subprocess.run([sys.executable,'-m','korix_adapter.client_package','--config',str(p)],capture_output=True,text=True,cwd=pathlib.Path(__file__).parent)
   self.assertNotEqual(r.returncode,0);self.assertIn('default Stratus requires actual driver',r.stderr)
