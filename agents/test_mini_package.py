import hashlib,json,os,pathlib,tempfile,unittest
from korix_adapter.mini_package import prepare
class MiniPackageTests(unittest.TestCase):
 def test_optional_exact_offline_context(self):
  source=os.environ.get('KORIX_MINI_SRE_SOURCE');wheels=os.environ.get('KORIX_MINI_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheel directory')
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'submit','inputSchema':{'type':'object'}}]));out=root/'out'
   prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out)
   manifest=json.loads((out/'manifest.json').read_text());self.assertFalse(manifest['verified_container'])
   for name,sha in manifest['files'].items():self.assertEqual(hashlib.sha256((out/name).read_bytes()).hexdigest(),sha)
   docker=(out/'Dockerfile').read_text();self.assertIn('--no-index --no-deps --require-hashes',docker);self.assertIn('USER 65534:65534',docker);self.assertNotIn('http',docker)
   self.assertTrue((out/'upstream/clients/mini_sre/LICENSE-mini-swe-agent').exists())
   launch=(out/'launch.py').read_text();self.assertIn('mini_profile import controls',launch);self.assertIn('entry[4]=str(limits["seconds"])',launch)
   self.assertFalse(manifest['staged']);self.assertNotIn('--staged',launch)
   self.assertTrue((out/'upstream/LICENSE.txt').exists());self.assertLess(sum(p.stat().st_size for p in out.rglob('*') if p.is_file()),8<<20)
   for base in ['python:latest','invalid']:
    with self.assertRaises(ValueError):prepare(source,wheels,catalog,base,root/'bad')
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out)
   catalog.write_text(json.dumps([{'name':'shell','description':'shell','inputSchema':{}},{'name':'submit','description':'submit','inputSchema':{}}]))
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad')
 def test_diagnosis_catalog_reuses_shared_upstream_stage_deadline(self):
  source=os.environ.get('KORIX_MINI_SRE_SOURCE');wheels=os.environ.get('KORIX_MINI_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheels')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','submit_diagnosis','submit']]))
   out=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'out')
   manifest=json.loads((out/'manifest.json').read_text());self.assertTrue(manifest['staged']);self.assertEqual(manifest['diagnosis_share'],2/3);self.assertIn('--staged',(out/'launch.py').read_text())
   entry=(out/'mini_entry.py').read_text();self.assertIn('driver.diagnosis_deadline(deadline,started)',entry);self.assertIn('call_offset=call_offset,index_offset=index_offset',entry)
 def test_optional_refuses_changed_or_linked_dependency(self):
  from unittest.mock import patch
  import shutil
  source=os.environ.get('KORIX_MINI_SRE_SOURCE');wheels=os.environ.get('KORIX_MINI_WHEELS')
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
   with patch('korix_adapter.mini_package.shutil.copyfile',mutate):
    with self.assertRaises(ValueError):prepare(*args)
   self.assertFalse((root/'bad').exists());self.assertFalse(list(root.glob('.mini-context-*')))

class ExpandedCatalogPackageTests(unittest.TestCase):
 def test_exact_expanded_catalog_entry_and_no_unknown_tools(self):
  source=os.environ.get('KORIX_MINI_SRE_SOURCE');wheels=os.environ.get('KORIX_MINI_WHEELS')
  if not source or not wheels:self.skipTest('exact source/wheels required')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['http_get','service_status','set_service_env','read_source','restore_sqlite_backup','submit']];catalog.write_text(json.dumps(tools))
   out=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'out')
   self.assertEqual(json.loads((out/'tools.json').read_text()),tools);self.assertIn("'--catalog', '/opt/korix/tools.json'",(out/'launch.py').read_text())
   tools.append({'name':'arbitrary_remote_tool','description':'no','inputSchema':{}});catalog.write_text(json.dumps(tools))
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad')
 def test_observation_workflow_copies_exact_result_class_and_fixed_contract(self):
  source=os.environ.get('KORIX_MINI_SRE_SOURCE');wheels=os.environ.get('KORIX_MINI_WHEELS')
  if not source or not wheels:self.skipTest('exact source/wheels required')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','http_get','submit']]))
   out=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'out',observe=True,http_contract={'path':'/','status':200})
   self.assertTrue(json.loads((out/'manifest.json').read_text())['weak_observation_workflow']);self.assertIn("'--observe'",(out/'launch.py').read_text());self.assertEqual(json.loads((out/'http-contract.json').read_text()),{'path':'/','status':200})
   self.assertEqual((out/'upstream/clients/stratus/weak_oracles/base_oracle.py').read_bytes(),(pathlib.Path(source)/'clients/stratus/weak_oracles/base_oracle.py').read_bytes());self.assertIn('COPY --chmod=0444 http-contract.json',(out/'Dockerfile').read_text())
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad',http_contract={'path':'/','status':200})
