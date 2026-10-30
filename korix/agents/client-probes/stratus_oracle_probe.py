"""Scripted weak-oracle MCP fixture, not an autonomous client or live Docker."""
import json,os
from pathlib import Path
from korix_adapter.control import controller
from korix_adapter.stratus_oracle_mcp import Endpoint,catalog
from korix_adapter.mcp import MCPServer
with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
 tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','http_get','submit']]
 server=MCPServer(Endpoint(Path('upstream_sregym'),channel,tools,{'cpu_percent':100,'memory_usage_bytes':4096},http_contract={'path':'/public-operation','status':200}),catalog(True))
 server.handle({'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}});server.handle({'jsonrpc':'2.0','method':'notifications/initialized'})
 for name in ['weak_status','weak_metrics']:
  response=server.handle({'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':name,'arguments':{}}})
  if 'error' in response or response['result']['isError']:raise RuntimeError('weak oracle refused')
  result=json.loads(response['result']['content'][0]['text'])
  if result['success'] is not True or result['independent_repair_verdict'] is not None:raise RuntimeError('scripted observation missing or invented verdict')
  response=server.handle({'jsonrpc':'2.0','id':3,'method':'tools/call','params':{'name':'weak_http','arguments':{}}})
 if response['result']['isError'] or json.loads(response['result']['content'][0]['text'])['success'] is not False:raise RuntimeError('functional weak check must detect injected public failure')
 # Both weak state observations can pass while the actual business operation fails.
 # Only the independent runner decides whether this scripted repair succeeds.
 if os.environ.get('KORIX_RADAR_FIXTURE_REPAIR')=='yes':
  if channel.call('set_env',{'key':'APP_MODE','value':'ok'}).get('ok') is not True:raise RuntimeError('repair refused')
 if os.environ.get('KORIX_RADAR_FIXTURE_REPAIR')=='yes':
  response=server.handle({'jsonrpc':'2.0','id':4,'method':'tools/call','params':{'name':'weak_http','arguments':{}}})
  if response['result']['isError'] or json.loads(response['result']['content'][0]['text'])['success'] is not True:raise RuntimeError('functional weak check must observe explicit repair')
 if channel.call('submit',{}).get('ok') is not True:raise RuntimeError('submission refused')
