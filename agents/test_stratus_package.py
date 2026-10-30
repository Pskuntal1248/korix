import hashlib,json,os,pathlib,tempfile,unittest
from korix_adapter.stratus_package import prepare
class StratusPackageTests(unittest.TestCase):
 def test_optional_exact_offline_context(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheel directory')
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'submit','inputSchema':{'type':'object'}}]));out=root/'out'
   prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out)
   manifest=json.loads((out/'manifest.json').read_text());self.assertFalse(manifest['verified_container'])
   for name,sha in manifest['files'].items():self.assertEqual(hashlib.sha256((out/name).read_bytes()).hexdigest(),sha)
   docker=(out/'Dockerfile').read_text();self.assertIn('--no-index --no-deps --require-hashes',docker);self.assertIn('USER 65534:65534',docker);self.assertNotIn('http',docker)
   self.assertTrue((out/'upstream/clients/stratus/stratus_agent/base_agent.py').exists())
   launch=(out/'launch.py').read_text();self.assertIn('stratus_profile import controls',launch);self.assertIn('entry[-1]=str(limits["steps"])',launch)
   self.assertTrue((out/'upstream/LICENSE.txt').exists());self.assertLess(sum(p.stat().st_size for p in out.rglob('*') if p.is_file()),64<<20)
   for base in ['python:latest','invalid']:
    with self.assertRaises(ValueError):prepare(source,wheels,catalog,base,root/'bad')
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out)
   catalog.write_text(json.dumps([{'name':'shell','description':'shell','inputSchema':{}},{'name':'submit','description':'submit','inputSchema':{}}]))
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad')
 def test_optional_refuses_changed_or_linked_dependency(self):
  from unittest.mock import patch
  import shutil
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional reviewed source and wheels')
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'submit','inputSchema':{}}]));copies=root/'wheels';shutil.copytree(wheels,copies);first=next(copies.glob('*.whl'));saved=first.read_bytes();first.write_bytes(b'changed')
   args=[source,copies,catalog,'python@sha256:'+'a'*64,root/'bad']
   with self.assertRaises(ValueError):prepare(*args)
   self.assertFalse((root/'bad').exists());first.unlink();first.symlink_to(pathlib.Path(wheels)/first.name)
   with self.assertRaises(ValueError):prepare(*args)
   first.unlink();first.write_bytes(saved)
   copy=shutil.copyfile
   def mutate(src,dst):
    result=copy(src,dst)
    if str(dst).endswith('.whl'):pathlib.Path(dst).write_bytes(b'changed during copy')
    return result
   with patch('korix_adapter.stratus_package.shutil.copyfile',mutate):
    with self.assertRaises(ValueError):prepare(*args)
   self.assertFalse((root/'bad').exists());self.assertFalse(list(root.glob('.stratus-context-*')))
