import hashlib,json,pathlib,tempfile,unittest
from korix_adapter.native_package import prepare
class NativePackageTests(unittest.TestCase):
 def test_offline_context_and_bounds(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);cat=root/'tools.json';cat.write_text(json.dumps([{'name':'submit','description':'submit','inputSchema':{}}]));base='python@sha256:'+'a'*64;out=root/'out'
   for options in [{'max_steps':0},{'max_steps':True},{'max_seconds':291}]:
    with self.assertRaises(ValueError):prepare(cat,base,out,**options)
   prepare(cat,base,out,max_steps=8,max_seconds=20)
   manifest=json.loads((out/'manifest.json').read_text());self.assertFalse(manifest['verified_container']);self.assertFalse(manifest['verified_autonomous_quality'])
   for name,sha in manifest['files'].items():self.assertEqual(hashlib.sha256((out/name).read_bytes()).hexdigest(),sha)
   docker=(out/'Dockerfile').read_text();self.assertNotIn('RUN ',docker);self.assertIn('USER 65534:65534',docker)
   with self.assertRaises(ValueError):prepare(cat,base,out)
