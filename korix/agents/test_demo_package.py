import hashlib,json,pathlib,tempfile,unittest
from korix_adapter.demo_package import prepare
class DemoPackageTests(unittest.TestCase):
 def test_offline_private_trigger_package_and_refusals(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);cat=root/'tools.json';cat.write_text(json.dumps([{'name':'submit','description':'submit','inputSchema':{}}]));script=root/'script.json';script.write_text('[{"tool":"submit","args":{}}]');out=root/'out';base='python@sha256:'+'a'*64
   for duration in [0,True,291]:
    with self.assertRaises(ValueError):prepare(cat,script,base,out,duration)
   prepare(cat,script,base,out,20);manifest=json.loads((out/'manifest.json').read_text());self.assertFalse(manifest['verified_container']);self.assertFalse(manifest['autonomous_agent']);self.assertFalse(manifest['upstream_driver_compatibility'])
   for name,digest in manifest['files'].items():self.assertEqual(hashlib.sha256((out/name).read_bytes()).hexdigest(),digest)
   self.assertIn("os.mkdir('/work/private-demo',0o700)",(out/'launch.py').read_text());self.assertNotIn('RUN ',(out/'Dockerfile').read_text())
   with self.assertRaises(ValueError):prepare(cat,script,base,out)
   script.write_text('[{"tool":"shell","args":{}},{"tool":"submit","args":{}}]')
   with self.assertRaises(ValueError):prepare(cat,script,base,root/'bad')
   self.assertFalse((root/'bad').exists());self.assertFalse(list(root.glob('.demo-context-*')))
