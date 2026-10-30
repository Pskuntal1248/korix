"""One scoped MCP endpoint for native tools plus operator-selected companions.

No primary model bridge is selected here. Vendor catalog/protocol compatibility
is a separate acceptance gate, not implied by this prepared combined endpoint.
"""
import argparse,json,sys,threading
from .control import controller,load_bounded
from .native import catalog_names
from .mcp import MCPServer
class Router:
 def __init__(self,channel,tools,source=None,scope=None,radar=False,jev=False,thresholds=None,rollback=False,service=None,http_contract=None):
  catalog_names(tools)
  import re
  if service is not None and (not isinstance(service,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',service)):raise ValueError('fixed declared service required')
  if http_contract is not None and thresholds is None:raise ValueError('HTTP companion requires explicit weak metrics/status configuration')
  if service is not None and rollback:raise ValueError('graph rollback not supported; single-app journal cannot be applied to a service')
  if not any([radar,jev,thresholds is not None,rollback]):raise ValueError('explicit companion selection required')
  self.channel=channel;self.lock=threading.RLock();self.routes={};self.tools=[t for t in tools if t['name']!='llm'];self.stopped=False
  router=self
  class SharedChannel:
   def call(self,name,args):
    if router.stopped:raise RuntimeError('Shared companion channel stopped')
    try:result=channel.call(name,args)
    except Exception:
     router.stopped=True;raise RuntimeError('Shared controller outcome unconfirmed') from None
    if not isinstance(result,dict) or result.get('ok') is not True or name=='submit':router.stopped=True
    return result
  shared=SharedChannel()
  def add(prefix,endpoint,catalog):
   for tool in catalog:
    name=prefix+tool['name']
    if name in self.routes or any(t['name']==name for t in self.tools):raise ValueError('companion tool name collision')
    self.routes[name]=(endpoint,tool['name']);self.tools.append(dict(tool,name=name))
  if radar:
   from .radar_port import RadarPort
   from .radar_mcp import Endpoint,catalog
   port=RadarPort(shared,tools,scope,[service] if service is not None else None);add('radar_',Endpoint(port),catalog(port))
  if jev:
   from .jev_controller import JevController
   from .jev_mcp import Endpoint,catalog
   add('',Endpoint(JevController(source,shared,scope,tools,service)),catalog())
  if thresholds is not None:
   from .stratus_oracle_mcp import Endpoint,catalog
   add('oracle_',Endpoint(source,shared,tools,thresholds,service=service,http_contract=http_contract),catalog(http_contract is not None))
  if rollback:
   from .rollback import EnvRollback
   from .rollback_mcp import Endpoint,catalog
   add('journal_',Endpoint(EnvRollback(shared,tools)),catalog())
  self.channel=shared
  if len(self.tools)>64:raise ValueError('combined fixed catalog exceeds bound')
 def call(self,name,args):
  with self.lock:
   if self.stopped:return {'ok':False,'error':'Combined endpoint stopped; no further effects.'}
   try:
    if name in self.routes:
     endpoint,local=self.routes[name];result=endpoint.call(local,args)
     # Weak unknown evidence is a successful protocol response, not permission
     # to bypass that endpoint's STOP through a different companion/native path.
     if getattr(endpoint,'stopped',False):self.stopped=True
    elif any(t['name']==name for t in self.tools):result=self.channel.call(name,args)
    else:return {'ok':False,'error':'Tool outside fixed combined catalog.'}
   except Exception:
    self.stopped=True;return {'ok':False,'error':'Combined action unconfirmed; endpoint stopped.'}
   if not isinstance(result,dict) or result.get('ok') is not True:self.stopped=True
   return result

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['socket','catalog']:p.add_argument('--'+key,required=True)
 p.add_argument('--source');p.add_argument('--scope');p.add_argument('--service');p.add_argument('--radar',action='store_true');p.add_argument('--jev',action='store_true');p.add_argument('--http-contract');p.add_argument('--thresholds');p.add_argument('--rollback',action='store_true');a=p.parse_args()
 with controller(a.socket) as channel:
  router=Router(channel,load_bounded(a.catalog),a.source,a.scope,a.radar,a.jev,load_bounded(a.thresholds) if a.thresholds else None,a.rollback,a.service,load_bounded(a.http_contract) if a.http_contract else None)
  MCPServer(router,router.tools).serve(sys.stdin,sys.stdout)
if __name__=='__main__':
 try:main()
 except Exception:raise SystemExit('Combined scoped endpoint stopped.')
