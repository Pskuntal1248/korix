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
   launch=(out/'launch.py').read_text();self.assertIn('stratus_profile import controls',launch);self.assertIn(']=str(limits["steps"])',launch)
   self.assertTrue((out/'upstream/LICENSE.txt').exists());self.assertLess(sum(p.stat().st_size for p in out.rglob('*') if p.is_file()),64<<20)
   for base in ['python:latest','invalid']:
    with self.assertRaises(ValueError):prepare(source,wheels,catalog,base,root/'bad')
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out)
   catalog.write_text(json.dumps([{'name':'shell','description':'shell','inputSchema':{}},{'name':'submit','description':'submit','inputSchema':{}}]))
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad')
 def test_optional_weak_status_preflight_packaged_source_and_launch(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheels')
  from korix_adapter.stratus_oracle import result_type
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);catalog=root/'tools.json'
   tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','submit']]
   catalog.write_text(json.dumps(tools));out=root/'out'
   prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out,status_preflight=True)
   result_type(out/'upstream')
   launch=(out/'launch.py').read_text();self.assertIn('--status-preflight',launch);self.assertIn('entry[14]=str(limits["steps"])',launch)
   self.assertTrue(json.loads((out/'manifest.json').read_text())['weak_status_preflight'])
   catalog.write_text(json.dumps(tools[1:]))
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad',status_preflight=True)
   self.assertFalse((root/'bad').exists())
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

class WorkflowPackageTests(unittest.TestCase):
 def test_optional_scoped_workflow_copies_fixed_config_and_source(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheels required')
  from korix_adapter.stratus_package import prepare
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','submit_diagnosis','submit']]))
   dest=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'context',workflow=True,thresholds={'cpu_percent':100},sustained_seconds=2)
   self.assertIn('korix_adapter.stratus_workflow',(dest/'launch.py').read_text());self.assertEqual(json.loads((dest/'thresholds.json').read_text()),{'cpu_percent':100})
   self.assertTrue((dest/'upstream/clients/stratus/weak_oracles/base_oracle.py').is_file());self.assertIn('thresholds.json',(dest/'Dockerfile').read_text());self.assertTrue(json.loads((dest/'manifest.json').read_text())['scoped_workflow'])

class GraphWorkflowPackageTests(unittest.TestCase):
 def test_optional_fixed_dependency_workflow_config(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheels required')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['service_status','service_metrics','submit_diagnosis','submit']]))
   dest=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'context',workflow=True,thresholds={'cpu_percent':100},service='db')
   launch=(dest/'launch.py').read_text();self.assertIn("'--service', 'db'",launch)
   self.assertEqual(json.loads((dest/'manifest.json').read_text())['observation_scope'],'declared-service')
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad',workflow=True,service='../db')
   self.assertFalse((root/'bad').exists())

class HTTPWorkflowPackageTests(unittest.TestCase):
 def test_optional_operator_fixed_contract_copied_and_entry_bound(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheels required')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','http_get','submit_diagnosis','submit']]))
   dest=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'context',workflow=True,http_contract={'path':'/ready','status':200})
   self.assertEqual(json.loads((dest/'http-contract.json').read_text()),{'path':'/ready','status':200});self.assertIn('--http-contract',(dest/'launch.py').read_text());self.assertIn('http-contract.json',(dest/'Dockerfile').read_text())
   self.assertTrue(json.loads((dest/'manifest.json').read_text())['weak_http_contract'])

class DiagnosisSummaryPackageTests(unittest.TestCase):
 def test_optional_exact_helper_prompt_and_switch_packaged(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheels')
  from korix_adapter.stratus_summary import verify
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['submit_diagnosis','submit']]))
   out=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'out',staged=True,diagnosis_summary=True)
   verify(out/'upstream');self.assertIn('--diagnosis-summary',(out/'launch.py').read_text());self.assertTrue(json.loads((out/'manifest.json').read_text())['diagnosis_summary'])
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad',diagnosis_summary=True)

class ValidateRetryPackageTests(unittest.TestCase):
 def test_explicit_bounded_visible_env_validate_package(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('optional exact source and wheels')
  from korix_adapter.stratus_summary import verify
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','app_status','http_get','submit_diagnosis','submit']];catalog.write_text(json.dumps(tools))
   out=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'out',validate_retry=True,http_contract={'path':'/','status':200},max_attempts=2)
   verify(out/'upstream');self.assertIn('stratus_validate',(out/'launch.py').read_text());self.assertEqual(json.loads((out/'manifest.json').read_text())['running_retry_attempts'],2);self.assertTrue((out/'upstream/clients/stratus/weak_oracles/base_oracle.py').is_file())
   tools.append({'name':'restart_app','description':'restart','inputSchema':{}});catalog.write_text(json.dumps(tools))
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad',validate_retry=True,http_contract={'path':'/','status':200})

class ActualDriverPackageTests(unittest.TestCase):
 def test_exact_driver_orchestration_copied_without_upstream_import_effects(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('exact reviewed source/wheels required')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','app_status','http_get','submit_diagnosis','submit']]))
   dest=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'context',validate_retry=True,actual_driver=True,http_contract={'path':'/','status':200})
   self.assertIn('korix_adapter.stratus_driver',(dest/'launch.py').read_text());self.assertTrue(json.loads((dest/'manifest.json').read_text())['actual_driver_orchestration'])
   for name in ['clients/stratus/stratus_agent/driver/driver.py','clients/stratus/configs/mitigation_agent_prompts.yaml']:
    self.assertEqual((dest/'upstream'/name).read_bytes(),(pathlib.Path(source)/name).read_bytes())

class ActualDriverNumericPackageTests(unittest.TestCase):
 def test_explicit_numeric_observer_is_packaged_without_default_thresholds(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('exact source/wheels required')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','app_status','app_metrics','http_get','submit_diagnosis','submit']]))
   out=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'context',validate_retry=True,actual_driver=True,http_contract={'path':'/','status':200},thresholds={'cpu_percent':100})
   self.assertIn('--metrics-thresholds',(out/'launch.py').read_text());self.assertEqual(json.loads((out/'thresholds.json').read_text()),{'cpu_percent':100})
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad',validate_retry=True,actual_driver=False,http_contract={'path':'/','status':200},thresholds={'cpu_percent':100})

class ActualDriverSourcePackageTests(unittest.TestCase):
 def test_source_undo_scope_and_bound_packaged_explicitly(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('exact source/wheels required')
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['read_source','write_source','rebuild_app','app_status','http_get','submit_diagnosis','submit']]))
   out=prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'context',validate_retry=True,actual_driver=True,capability_preflight=True,http_contract={'path':'/','status':200},source_editable_paths=['server.py'],controller_output_bound=65536)
   self.assertIn('--capability-preflight',(out/'launch.py').read_text());self.assertTrue((out/'upstream/clients/stratus/stratus_agent/driver/preflight.py').is_file());self.assertIn('--source-editable-paths',(out/'launch.py').read_text());self.assertIn('source-editable.json',(out/'Dockerfile').read_text());self.assertEqual(json.loads((out/'source-editable.json').read_text()),['server.py'])
   self.assertEqual(json.loads((out/'manifest.json').read_text())['rollback_scope'],'small-source-candidates')
   with self.assertRaises(ValueError):prepare(source,wheels,catalog,'python@sha256:'+'a'*64,root/'bad',validate_retry=True,actual_driver=True,http_contract={'path':'/','status':200},source_editable_paths=['server.py'])
 def test_controller_lifecycle_is_wired_offline(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('exact source and wheels required')
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['benchmark_status','get_env','set_env','app_status','http_get','submit_diagnosis','submit']]))
   out=root/'out';prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out,actual_driver=True,validate_retry=True,http_contract={'path':'/','status':200},controller_lifecycle=True)
   self.assertIn('--controller-lifecycle',(out/'launch.py').read_text());self.assertTrue(json.loads((out/'manifest.json').read_text())['controller_lifecycle'])
 def test_graph_lifecycle_telemetry_context(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');wheels=os.environ.get('KORIX_STRATUS_WHEELS')
  if not source or not wheels:self.skipTest('exact source/wheels')
  with tempfile.TemporaryDirectory() as tmp:
   root=pathlib.Path(tmp);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['wait_tool','get_alerts','get_metrics','benchmark_status','get_service_env','set_service_env','service_status','service_http_get','submit_diagnosis','submit']]))
   out=root/'out';prepare(source,wheels,catalog,'python@sha256:'+'a'*64,out,actual_driver=True,validate_retry=True,http_contract={'path':'/','status':200},graph_service='app',controller_lifecycle=True,alert_namespace='app')
   self.assertTrue((out/'upstream/clients/stratus/weak_oracles/alert_oracle.py').exists());self.assertIn('--alert-namespace',(out/'launch.py').read_text())
   self.assertIn('--graph-service',(out/'launch.py').read_text());self.assertEqual(json.loads((out/'manifest.json').read_text())['graph_service'],'app')
