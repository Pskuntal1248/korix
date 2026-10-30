import hashlib,json,pathlib,tempfile,unittest
from korix_adapter.control_package import prepare
class ControlPackageTests(unittest.TestCase):
 def test_offline_context_and_atomic_refusals(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'submit','inputSchema':{}}]));script=root/'script.json';script.write_text('[{"tool":"submit","args":{}}]');base='python@sha256:'+'a'*64
   for options in [{'negative':True},{'script':script}]:
    out=root/('negative' if 'negative' in options else 'scripted');prepare(catalog,base,out,**options)
    manifest=json.loads((out/'manifest.json').read_text());self.assertFalse(manifest['verified_container']);self.assertFalse(manifest['autonomous_agent'])
    for name,sha in manifest['files'].items():self.assertEqual(hashlib.sha256((out/name).read_bytes()).hexdigest(),sha)
    docker=(out/'Dockerfile').read_text();self.assertNotIn('RUN ',docker);self.assertIn('USER 65534:65534',docker)
    with self.assertRaises(ValueError):prepare(catalog,base,out,**options)
   for options in [{},{'script':script,'negative':True}]:
    with self.assertRaises(ValueError):prepare(catalog,base,root/'bad',**options)
   script.write_text('[{"tool":"shell","args":{"command":"x"}},{"tool":"submit","args":{}}]')
   with self.assertRaises(ValueError):prepare(catalog,base,root/'bad',script=script)
   self.assertFalse((root/'bad').exists());self.assertFalse(list(root.glob('.control-context-*')))
