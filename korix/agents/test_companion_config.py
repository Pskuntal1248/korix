import json,os,stat,tempfile,unittest
from pathlib import Path
from korix_adapter.companion_config import build,write
ROOT=Path(__file__).resolve().parent
class CompanionConfigTests(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.root=Path(self.temp.name);self.catalog=self.root/'tools.json';self.catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{'type':'object'}} for n in ['app_status','submit']]))
  # Canonical real executable path, not a system symlink.
  self.python=Path('/usr/bin/python3').resolve()
 def values(self):return dict(python=self.python,modules=ROOT,controller_socket=self.root/'future.sock',catalog_file=self.catalog,scope='opaque-run-1')
 def test_exact_companion_entries_no_execution_private_atomic_config(self):
  jev=build('jev',source=ROOT/'upstream_sregym',**self.values());radar=build('radar-style',**self.values())
  self.assertEqual(jev['args'][1],'korix_adapter.jev_mcp');self.assertEqual(radar['args'][1],'korix_adapter.radar_mcp');self.assertNotIn('token',str(jev).lower());self.assertFalse((self.root/'future.sock').exists())
  output=write({'jev':jev,'radar_style':radar},self.root/'mcp.json');self.assertEqual(stat.S_IMODE(output.stat().st_mode),0o400)
  with self.assertRaises(ValueError):write({},output)
 def test_fixed_stratus_numeric_and_status_companion(self):
  self.catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','submit']]))
  thresholds=self.root/'ceilings.json';thresholds.write_text(json.dumps({'cpu_percent':100}))
  entry=build('stratus-oracle',source=ROOT/'upstream_sregym',thresholds=thresholds,**self.values())
  self.assertEqual(entry['args'][1],'korix_adapter.stratus_oracle_mcp');self.assertNotIn('--scope',entry['args']);self.assertIn(str(thresholds),entry['args'])
  thresholds.write_text('{}')
  with self.assertRaises(ValueError):build('stratus-oracle',source=ROOT/'upstream_sregym',thresholds=thresholds,**self.values())
 def test_scoped_rollback_companion_no_selectors_or_execution(self):
  self.catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','submit']]))
  entry=build('rollback',**self.values());self.assertEqual(entry['args'][1],'korix_adapter.rollback_mcp');self.assertNotIn('--scope',entry['args'])
  with self.assertRaises(ValueError):build('rollback',services=['api'],**self.values())
 def test_unprepared_broad_or_wrong_scopes_refuse(self):
  for kwargs in [dict(source=None),dict(source=ROOT/'upstream_sregym',scope='../../other'),dict(source=ROOT/'upstream_sregym',services=['api'])]:
   values=self.values();values.update(kwargs)
   with self.assertRaises(ValueError):build('jev',**values)
  (self.root/'future.sock').write_text('not socket')
  with self.assertRaises(ValueError):build('radar-style',**self.values())
if __name__=='__main__':unittest.main()

class GraphJevConfigTests(unittest.TestCase):
 setUp=CompanionConfigTests.setUp
 values=CompanionConfigTests.values
 def test_fixed_jev_graph_service_config_without_execution(self):
  self.catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['service_status','submit']]))
  entry=build('jev',source=ROOT/'upstream_sregym',services=['db'],**self.values());self.assertEqual(entry['args'][-2:],['--service','db'])
  self.assertFalse((self.root/'future.sock').exists())
  with self.assertRaises(ValueError):build('jev',source=ROOT/'upstream_sregym',services=['db','api'],**self.values())

class HTTPCompanionConfigTests(unittest.TestCase):
 setUp=CompanionConfigTests.setUp
 values=CompanionConfigTests.values
 def test_fixed_http_contract_path_only_for_weak_oracle(self):
  self.catalog.write_text(json.dumps([{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','http_get','submit']]))
  thresholds=self.root/'ceilings.json';thresholds.write_text('{"cpu_percent":100}')
  contract=self.root/'http.json';contract.write_text('{"path":"/ready","status":200}')
  entry=build('stratus-oracle',source=ROOT/'upstream_sregym',thresholds=thresholds,http_contract=contract,**self.values());self.assertEqual(entry['args'][-2:],['--http-contract',str(contract)])
  with self.assertRaises(ValueError):build('radar-style',http_contract=contract,**self.values())
  contract.write_text('{"path":"https://other.invalid","status":200}')
  with self.assertRaises(ValueError):build('stratus-oracle',source=ROOT/'upstream_sregym',thresholds=thresholds,http_contract=contract,**self.values())
