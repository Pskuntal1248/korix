"""Scripted rollback process fixture, no autonomous/live-Docker claim."""
import json,os
from korix_adapter.control import controller
from korix_adapter.rollback import EnvRollback
from korix_adapter.companion_router import Router
from korix_adapter.mcp import MCPServer
with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
 tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','submit']]
 router=Router(channel,tools,rollback=True)
 server=MCPServer(router,router.tools)
 server.handle({'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}});server.handle({'jsonrpc':'2.0','method':'notifications/initialized'})
 def call(name,args):
  response=server.handle({'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':'journal_'+name,'arguments':args}})
  if 'error' in response or response['result']['isError']:raise RuntimeError('journal fixture refused')
  return json.loads(response['result']['content'][0]['text'])
 call('change',{'key':'APP_MODE','value':'temporary'});call('rollback',{})
 if call('history',{})['pending']!=0:raise RuntimeError('journal not emptied')
 if os.environ.get('KORIX_RADAR_FIXTURE_REPAIR')=='yes':call('change',{'key':'APP_MODE','value':'ok'})
 if not channel.call('submit',{})['ok']:raise RuntimeError('submission refused')
