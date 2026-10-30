import json,unittest
from pathlib import Path
from korix_adapter.stratus_http import HTTPOracle
SOURCE=Path(__file__).parent/'upstream_sregym'
class C:
 def __init__(self,value):self.value=value;self.calls=[]
 def call(self,n,a):self.calls.append((n,a));return {'ok':True,'output':json.dumps(self.value)}
class HTTPOracleTests(unittest.TestCase):
 def test_explicit_status_body_single_app_and_graph_scope(self):
  for service in [None,'db']:
   c=C({'status':200,'body':'public ready','truncated':False});o=HTTPOracle(SOURCE,c,{'path':'/ready','status':200,'body_contains':'ready'},service)
   self.assertTrue(o.sample().success);self.assertEqual(c.calls,[('service_http_get',{'path':'/ready','service':'db'})] if service else [('http_get',{'path':'/ready'})])
 def test_known_http_failure_not_unknown_and_not_repair_verdict(self):
  c=C({'status':503,'body':'broken','truncated':False});self.assertFalse(HTTPOracle(SOURCE,c,{'path':'/','status':200}).sample().success)
 def test_truncated_malformed_or_refused_stops_without_second_observation(self):
  for value in [{'status':200,'body':'ok','truncated':True},{'status':True,'body':'ok','truncated':False},{'status':200,'body':7,'truncated':False},{},[]]:
   c=C(value);o=HTTPOracle(SOURCE,c,{'path':'/','status':200})
   for _ in range(2):self.assertIsNone(o.sample().success)
   self.assertEqual(len(c.calls),1)
 def test_invalid_host_selector_contract_or_scope_has_no_effect(self):
  for contract in [{'path':'https://example.com','status':200},{'path':'//other','status':200},{'path':'/','status':True},{'path':'/','status':200,'hidden_check':'grade'},{'path':'/','status':200,'body_contains':''}]:
   c=C({})
   with self.assertRaises(ValueError):HTTPOracle(SOURCE,c,contract)
   self.assertEqual(c.calls,[])
 def test_sustained_window_never_extends_deadline(self):
  c=C({'status':200,'body':'ok','truncated':False});now=[0.];o=HTTPOracle(SOURCE,c,{'path':'/','status':200},clock=lambda:now[0],sleep=lambda n:now.__setitem__(0,now[0]+n))
  self.assertTrue(o.validate(5,2,1).success);self.assertEqual(now[0],2);self.assertIsNone(o.validate(3,2,1).success);self.assertEqual(now[0],3)

class MCPFunctionalTests(unittest.TestCase):
 def test_fixed_no_argument_http_endpoint_in_combined_mcp_catalog(self):
  from korix_adapter.companion_router import Router
  tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','http_get','submit']]
  c=C({'status':200,'body':'ready','truncated':False});r=Router(c,tools,SOURCE,'opaque-run-1',thresholds={'cpu_percent':100},http_contract={'path':'/ready','status':200})
  self.assertIn('oracle_weak_http',{t['name'] for t in r.tools});self.assertTrue(json.loads(r.call('oracle_weak_http',{})['output'])['success']);self.assertEqual(c.calls,[('http_get',{'path':'/ready'})])
  self.assertFalse(r.call('oracle_weak_http',{'path':'/private'})['ok']);self.assertEqual(len(c.calls),1)

class KnownStoppedTests(unittest.TestCase):
 def test_exact_owned_stopped_observation_is_known_false_not_http_success(self):
  for state in ['exited','dead']:
   c=C({'kind':'app_state','reason':'app_not_running','running':False,'state':state,'exit_code':137})
   self.assertFalse(HTTPOracle(SOURCE,c,{'path':'/records','status':200}).sample().success)
 def test_ambiguous_state_cannot_continue_as_known_failure(self):
  for state in [{'kind':'app_state','reason':'app_not_running','running':True,'state':'running','exit_code':0},{'kind':'app_state','reason':'app_not_running','running':False,'state':'exited','exit_code':True}]:
   c=C(state);o=HTTPOracle(SOURCE,c,{'path':'/','status':200});self.assertIsNone(o.sample().success);self.assertIsNone(o.sample().success);self.assertEqual(len(c.calls),1)
