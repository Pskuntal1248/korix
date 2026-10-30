"""Exact key-scoped graph config/env LIFO undo. No data/image/CPU/network reset."""
from .chat_bridge import strict_json
class GraphRollback:
 def __init__(self,channel,catalog):
  from .native import catalog_names
  names=catalog_names(catalog);self.kinds={}
  for kind in ['env','config']:
   if 'set_service_'+kind in names:
    if 'get_service_'+kind not in names:raise ValueError('matching scoped key read required')
    self.kinds['set_service_'+kind]='get_service_'+kind
  if not self.kinds:raise ValueError('explicit graph reversible keys required')
  self.channel=channel;self.entries=[];self.stopped=False;self.dirty=False
 def read(self,tool,args):
  result=self.channel.call(self.kinds[tool],{'service':args['service'],'key':args['key']})
  if not isinstance(result,dict) or result.get('ok') is not True:raise RuntimeError('graph key read refused')
  raw=result.get('output')
  if not isinstance(raw,str) or len(raw.encode())>=16384:raise RuntimeError('complete graph key receipt required')
  obj=strict_json(raw)
  if not isinstance(obj,dict) or set(obj)!={'value'} or not isinstance(obj['value'],str) or len(obj['value'].encode())>4096:raise RuntimeError('exact graph key required')
  return obj['value']
 def write(self,tool,args):
  result=self.channel.call(tool,args)
  if not isinstance(result,dict) or result.get('ok') is not True:raise RuntimeError('graph change unconfirmed')
 def call(self,name,args):
  if self.stopped:raise RuntimeError('graph undo stopped')
  if name=='rollback':
   if args or not self.entries:raise ValueError('one graph change required')
   tool,selector,before,current=self.entries[-1]
   try:
    if self.read(tool,selector)!=current:raise RuntimeError('graph key drift')
    self.write(tool,dict(selector,value=before))
    if self.read(tool,selector)!=before:raise RuntimeError('graph undo readback mismatch')
   except Exception:self.stopped=True;raise RuntimeError('graph undo unconfirmed; STOP') from None
   self.entries.pop();return {'restored_declared_key':True,'pending':len(self.entries),'repair_passed':None}
  if name not in self.kinds or not isinstance(args,dict) or set(args)!={'service','key','value'} or any(not isinstance(v,str) for v in args.values()) or len(self.entries)>=20:raise ValueError('bounded declared graph key change required')
  try:
   before=self.read(name,args)
   if before==args['value']:return {'changed':False,'pending':len(self.entries)}
   self.write(name,args)
   if self.read(name,args)!=args['value']:raise RuntimeError('graph key readback mismatch')
  except Exception:self.stopped=True;raise RuntimeError('graph change unconfirmed; STOP') from None
  self.entries.append((name,{'service':args['service'],'key':args['key']},before,args['value']));return {'changed':True,'pending':len(self.entries),'repair_passed':None}
