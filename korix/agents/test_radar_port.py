import unittest
from korix_adapter.radar_port import RadarPort
class Channel:
 def __init__(self):self.calls=[];self.refuse=False
 def call(self,name,args):self.calls.append((name,args));return {'ok':not self.refuse,'output':'scoped observation'}
def catalog(names):return [{'name':n,'description':n,'inputSchema':{'type':'object'}} for n in list(names)+['submit']]
class RadarPortTests(unittest.TestCase):
 def test_fixed_single_app_tools_timeline_and_no_secret_values(self):
  c=Channel();r=RadarPort(c,catalog(['app_status','logs','set_env','restart_app']),'opaque-run-1')
  self.assertEqual(r.call('topology',{})['services'],['app']);self.assertFalse(c.calls)
  r.call('status',{});r.call('set_env',{'key':'APP_MODE','value':'sensitive-fixture'});r.call('restart',{})
  events=r.call('events',{'after':1})['events'];self.assertEqual(len(events),2);self.assertNotIn('sensitive-fixture',str(events));self.assertEqual(c.calls[-1],('restart_app',{}))
 def test_multiservice_scope_no_selector_bypass(self):
  c=Channel();r=RadarPort(c,catalog(['service_status','service_logs','restart_service']),'opaque-run-1',['api','db'])
  r.call('logs',{'service':'api'});self.assertEqual(c.calls,[('service_logs',{'service':'api'})])
  for name,args in [('logs',{'service':'hidden'}),('logs',{'service':'api','tail':'all'}),('exec',{'command':'ls'}),('set_env',{'service':'api','key':'A','value':'b'})]:
   with self.assertRaises(ValueError):r.call(name,args)
  self.assertEqual(len(c.calls),1)
 def test_refusal_unknown_stop_and_no_retry_or_erased_timeline(self):
  c=Channel();c.refuse=True;r=RadarPort(c,catalog(['app_status']),'opaque-run-1')
  with self.assertRaises(RuntimeError):r.call('status',{})
  c.refuse=False
  with self.assertRaises(RuntimeError):r.call('status',{})
  self.assertEqual(len(c.calls),1);self.assertEqual(r.events[0]['status'],'refused')
 def test_reserved_and_unbounded_env_refuse_before_action(self):
  c=Channel();r=RadarPort(c,catalog(['set_env']),'opaque-run-1')
  for args in [{'key':'KORIX_KEY','value':'x'},{'key':'X','value':'\0'},{'key':'X','value':'x'*4097}]:
   with self.assertRaises(ValueError):r.call('set_env',args)
  self.assertFalse(c.calls)

class RadarMCPTests(unittest.TestCase):
 def test_declared_mcp_inventory_scoped_route_and_no_broad_radar_tools(self):
  from korix_adapter.radar_mcp import Endpoint,catalog as mcp_catalog
  from korix_adapter.mcp import MCPServer
  c=Channel();port=RadarPort(c,catalog(['app_status','set_env']),'opaque-run-1');tools=mcp_catalog(port);self.assertEqual({t['name'] for t in tools},{'topology','events','status','set_env'})
  s=MCPServer(Endpoint(port),tools);s.handle({'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}});s.handle({'jsonrpc':'2.0','method':'notifications/initialized'})
  result=s.handle({'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':'status','arguments':{}}});self.assertFalse(result['result']['isError']);self.assertEqual(c.calls,[('app_status',{})])
  self.assertIn('error',s.handle({'jsonrpc':'2.0','id':3,'method':'tools/call','params':{'name':'exec_pod','arguments':{'command':'ls'}}}))

if __name__=='__main__':unittest.main()
