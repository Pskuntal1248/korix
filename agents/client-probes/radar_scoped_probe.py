"""Scripted Docker-native Radar-style MCP fixture, not an actual Radar client."""
import json,os
from korix_adapter.control import controller
from korix_adapter.radar_port import RadarPort
from korix_adapter.radar_mcp import Endpoint,catalog
from korix_adapter.mcp import MCPServer
with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
 tools=[{'name':n,'description':n,'inputSchema':{'type':'object'}} for n in ['app_status','set_env','submit']]
 port=RadarPort(channel,tools,'opaque-run-1');s=MCPServer(Endpoint(port),catalog(port))
 s.handle({'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}});s.handle({'jsonrpc':'2.0','method':'notifications/initialized'})
 def call(name,args):
  r=s.handle({'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':name,'arguments':args}})
  if 'error' in r or r['result']['isError']:raise RuntimeError('Radar-style fixture refused')
  return json.loads(r['result']['content'][0]['text'])
 call('topology',{});call('status',{})
 if os.environ.get('KORIX_RADAR_FIXTURE_REPAIR')=='yes':call('set_env',{'key':'APP_MODE','value':'ok'})
 timeline=call('events',{})
 if any('value' in event or 'key' in event for event in timeline['events']):raise RuntimeError('timeline exposes config')
 if not channel.call('submit',{})['ok']:raise RuntimeError('submission refused')
