"""Docker-native Radar-style MCP companion, not Radar/Kubernetes compatibility."""
import argparse,json,sys
from .control import controller,load_bounded
from .mcp import MCPServer
from .radar_port import RadarPort

def catalog(port):
 tools=[]
 def tool(name,desc,props,required):return {'name':name,'description':desc,'inputSchema':{'type':'object','properties':props,'required':required,'additionalProperties':False}}
 tools.append(tool('topology','Declared scoped Docker topology only, not Kubernetes discovery.',{},[]))
 tools.append(tool('events','Local scoped port action timeline, not cluster/Docker history.',{'after':{'type':'integer','minimum':0}},[]))
 for name,target in port.routes().items():
  if target not in port.names:continue
  props={'service':{'type':'string','enum':list(port.services)}} if port.services else {}
  if name=='set_env':props.update({'key':{'type':'string','maxLength':128},'value':{'type':'string','maxLength':4096}})
  tools.append(tool(name,'Scoped Docker '+name+' through controller policy. Acceptance is not repair success.',props,list(props)))
 return tools

class Endpoint:
 def __init__(self,port):self.port=port
 def call(self,name,args):
  try:return {'ok':True,'output':json.dumps(self.port.call(name,args),separators=(',',':'))}
  except (ValueError,RuntimeError,OSError):return {'ok':False,'error':'Scoped operation refused or unconfirmed; do not retry effects.'}

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--socket',required=True);p.add_argument('--catalog',required=True);p.add_argument('--scope',required=True);p.add_argument('--service',action='append',default=[]);a=p.parse_args()
 with controller(a.socket) as channel:
  port=RadarPort(channel,load_bounded(a.catalog),a.scope,a.service)
  MCPServer(Endpoint(port),catalog(port)).serve(sys.stdin,sys.stdout)
if __name__=='__main__':
 try:main()
 except (ValueError,RuntimeError,OSError):raise SystemExit('Scoped Radar-style companion stopped.')
