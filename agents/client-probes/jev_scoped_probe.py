"""Local integration fixture: actual pinned Jev core + MCP + broker, not agent quality."""
import json,os
from pathlib import Path
from korix_adapter.control import controller
from korix_adapter.jev_controller import JevController
from korix_adapter.jev_mcp import Endpoint,catalog
from korix_adapter.mcp import MCPServer
# The test fixture is fixed script, not a primary agent or hidden evaluator.
with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as c:
 tools=[{'name':n,'description':n,'inputSchema':{'type':'object'}} for n in ['app_status','submit']]
 j=JevController(Path(__file__).resolve().parents[1]/'upstream_sregym',c,'opaque-fixture-1',tools)
 s=MCPServer(Endpoint(j),catalog())
 s.handle({'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}});s.handle({'jsonrpc':'2.0','method':'notifications/initialized'})
 tests=[{'hypothesis':'candidate '+str(i),'command':'status api','supports_if':'unhealthy','rejects_if':'healthy'} for i in range(3)]
 def call(name,args):
  response=s.handle({'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':name,'arguments':args}})
  if response.get('error') or response['result']['isError']:raise RuntimeError('Jev fixture refused')
  return json.loads(response['result']['content'][0]['text'])
 call('jev_plan',{'observations':{},'tests':tests})
 # First scoped app observation distinguishes the scripted fresh attempts.
 # The caller separately authors/applies its action; Jev only reviews it.
 result=c.call('get_env',{})
 if not result['ok']:raise RuntimeError('observation refused')
 if os.environ.get('KORIX_JEV_FIXTURE_REPAIR')=='yes':
  if not c.call('set_env',{'key':'APP_MODE','value':'ok'})['ok']:raise RuntimeError('scripted repair refused')
 r=call('jev_review_submit',{'stage':'mitigation','observations':{'visible':result.get('output','')},'diagnosis':'authored config hypothesis','applied_action':'authored fixture action'})
 if r.get('status')!='accepted' or r.get('repair_passed') is not None:raise RuntimeError('unconfirmed acceptance')
