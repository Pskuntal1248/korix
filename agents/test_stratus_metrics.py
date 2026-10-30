import json,unittest
from pathlib import Path
from korix_adapter.stratus_metrics import MetricsOracle
SOURCE=Path(__file__).parent/'upstream_sregym'
class C:
 def __init__(self,values):self.values=values;self.calls=[]
 def call(self,name,args):self.calls.append((name,args));return {'ok':True,'output':json.dumps(self.values)}
class MetricsTests(unittest.TestCase):
 def test_known_fail_unknown_and_scoped_dispatch(self):
  for value,expected in [(1,True),(101,False),(None,None),(True,None),('1',None),(-1,None)]:
   c=C({'cpu_percent':value});r=MetricsOracle(SOURCE,c,{'cpu_percent':100},'api').sample()
   self.assertIs(r.success,expected);self.assertEqual(c.calls,[('service_metrics',{'service':'api'})])
 def test_exact_sustained_window_and_deadline(self):
  now=[0.];c=C({'memory_usage_bytes':100})
  oracle=MetricsOracle(SOURCE,c,{'memory_usage_bytes':100},clock=lambda:now[0],sleep=lambda s:now.__setitem__(0,now[0]+s))
  self.assertTrue(oracle.validate(5,2,1).success);self.assertEqual(len(c.calls),3)
  self.assertIsNone(oracle.validate(3,2,1).success);self.assertEqual(now[0],3)
  self.assertTrue(all(name=='app_metrics' and args=={} for name,args in c.calls))
 def test_no_inferred_hidden_thresholds_or_unsafe_scope(self):
  for thresholds in [{},{'private_grade':1},{'cpu_percent':float('nan')},{'cpu_percent':True}]:
   with self.assertRaises(ValueError):MetricsOracle(SOURCE,C({}),thresholds)
  with self.assertRaises(ValueError):MetricsOracle(SOURCE,C({}),{'cpu_percent':1},'../db')
class EndpointTests(unittest.TestCase):
 def test_fixed_readonly_mcp_tools_stop_after_unknown(self):
  from korix_adapter.stratus_oracle_mcp import Endpoint,catalog
  from korix_adapter.mcp import MCPServer
  tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','submit']]
  c=C({'cpu_percent':5});e=Endpoint(SOURCE,c,tools,{'cpu_percent':10});server=MCPServer(e,catalog())
  server.handle({'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}});server.handle({'jsonrpc':'2.0','method':'notifications/initialized'})
  response=server.handle({'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':'weak_metrics','arguments':{}}})
  self.assertIn('true',json.dumps(response));self.assertEqual(c.calls,[('app_metrics',{})])
  unknown=e.call('weak_status',{});self.assertIsNone(json.loads(unknown['output'])['success']);self.assertFalse(e.call('weak_metrics',{})['ok']);self.assertEqual(len(c.calls),2)
  self.assertFalse(e.call('submit',{})['ok'])

class UnknownLatchTests(unittest.TestCase):
 def test_direct_numeric_oracle_cannot_retry_after_unknown_receipt(self):
  c=C({});o=MetricsOracle(SOURCE,c,{'cpu_percent':100});self.assertIsNone(o.sample().success);c.values={'cpu_percent':1};self.assertIsNone(o.sample().success);self.assertEqual(len(c.calls),1)
