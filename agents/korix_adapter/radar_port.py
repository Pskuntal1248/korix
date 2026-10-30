"""Docker-native Radar-style scoped observation/change companion.

Not Radar wire compatibility, Kubernetes semantics, or arbitrary container exec.
Only fixed controller catalog and opaque run/service IDs are visible. No Docker
socket, cluster credential, shell, URL, apply/delete or hidden grader exists.
"""
import json,re,threading
from .native import catalog_names
from .jev import bounded
class RadarPort:
 def __init__(self,channel,catalog,scope,services=None):
  self.names=catalog_names(catalog);self.channel=channel
  if not isinstance(scope,str) or not re.fullmatch('[a-z0-9][a-z0-9-]{0,62}',scope):raise ValueError('opaque run scope required')
  self.scope=scope;self.services=tuple(services or [])
  if len(self.services)>16 or len(set(self.services))!=len(self.services) or any(not isinstance(x,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',x) for x in self.services):raise ValueError('fixed scoped service IDs required')
  self.lock=threading.Lock();self.events=[];self.sequence=0;self.stopped=False
 def routes(self):
  if self.services:return {'status':'service_status','logs':'service_logs','metrics':'service_metrics','restart':'restart_service','set_env':'set_service_env'}
  return {'status':'app_status','logs':'logs','metrics':'app_metrics','restart':'restart_app','set_env':'set_env'}
 def call(self,name,args):
  if not isinstance(args,dict):raise ValueError('object arguments required')
  with self.lock:
   if self.stopped:raise RuntimeError('scoped Radar port stopped')
   if name=='topology':
    if args:raise ValueError('topology takes no selectors')
    return {'scope':self.scope,'kind':'declared Docker services, not Kubernetes discovery','services':list(self.services) if self.services else ['app'],'capabilities':sorted(k for k,v in self.routes().items() if v in self.names)}
   if name=='events':
    if set(args)-{'after'} or type(args.get('after',0)) is not int or args.get('after',0)<0:raise ValueError('bounded numeric timeline cursor required')
    return {'scope':self.scope,'events':[e for e in self.events if e['sequence']>args.get('after',0)],'last_sequence':self.sequence,'kind':'local scoped port actions only, not Docker/cluster event history'}
   routes=self.routes()
   if name not in routes or routes[name] not in self.names:raise ValueError('capability not declared')
   required={'service'} if self.services else set()
   if name=='set_env':required|={'key','value'}
   if set(args)!=required or any(not isinstance(v,str) for v in args.values()):raise ValueError('exact scoped string arguments required')
   if self.services and args['service'] not in self.services:raise ValueError('service outside fixed scope')
   if name=='set_env' and (not re.fullmatch('[A-Za-z_][A-Za-z0-9_]{0,127}',args['key']) or args['key'].upper().startswith('KORIX_') or len(args['value'])>4096 or '\x00' in args['value']):raise ValueError('bounded non-reserved visible environment key/value required')
   if len(self.events)>=256:self.stopped=True;raise RuntimeError('timeline bound reached; stop rather than drop actions')
   self.sequence+=1
   event={'sequence':self.sequence,'operation':name,'service':args.get('service','app'),'status':'unconfirmed'};self.events.append(event)
   try:response=self.channel.call(routes[name],args)
   except (ValueError,RuntimeError,OSError):self.stopped=True;raise RuntimeError('controller action unconfirmed; do not retry') from None
   if not isinstance(response,dict) or response.get('ok') is not True:self.stopped=True;event['status']='refused';raise RuntimeError('controller refused; stop scoped port')
   output=response.get('output','')
   if not isinstance(output,str) or len(output.encode())>16384:self.stopped=True;raise RuntimeError('complete bounded output required')
   event['status']='accepted'
   return {'scope':self.scope,'sequence':self.sequence,'operation':name,'output':output,'repair_passed':None}
