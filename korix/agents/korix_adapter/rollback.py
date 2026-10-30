"""Scoped single-app visible-env rollback journal, not upstream Stratus parity.

Records only controller-visible existing non-secret environment values. A change
must be read back exactly before journal acceptance. Rollback is LIFO and checks
that the expected current value has not drifted before restoring it. Unknown
mutation/readback closes the journal; no automatic retry/rollback is attempted.
No source/data/network/image/cluster reset or preservation guarantee is inferred.
"""
import re,threading
class EnvRollback:
 def __init__(self,channel,catalog):
  from .native import catalog_names
  if not {'get_env','set_env'}<=catalog_names(catalog):raise ValueError('explicit scoped visible read/write tools required')
  self.channel=channel;self.entries=[];self.stopped=False;self.lock=threading.Lock()
 def observe(self,key):
  response=self.channel.call('get_env',{})
  if not isinstance(response,dict) or response.get('ok') is not True:raise RuntimeError('visible environment unavailable')
  raw=response.get('output','')
  if not isinstance(raw,str) or len(raw.encode())>16384:raise RuntimeError('complete bounded visible environment required')
  values=[]
  for line in raw.splitlines():
   if line.startswith(key+'='):values.append(line[len(key)+1:])
  if len(values)!=1 or values[0].startswith('<hidden:') or len(values[0])>4096 or '\x00' in values[0]:raise RuntimeError('existing exact visible non-secret value required')
  return values[0]
 def write(self,key,value):
  response=self.channel.call('set_env',{'key':key,'value':value})
  if not isinstance(response,dict) or response.get('ok') is not True:raise RuntimeError('environment change refused or unconfirmed')
 def call(self,name,args):
  if not isinstance(args,dict):raise ValueError('object arguments required')
  with self.lock:
   if self.stopped:raise RuntimeError('rollback journal stopped; no automatic recovery')
   if name=='history':
    if args:raise ValueError('history has no arguments')
    return {'pending':len(self.entries),'operations':[{'sequence':i+1,'kind':'visible_env'} for i in range(len(self.entries))],'values_disclosed':False,'full_stratus_rollback':False}
   if name=='change':
    if set(args)!={'key','value'} or any(not isinstance(v,str) for v in args.values()) or not re.fullmatch('[A-Za-z_][A-Za-z0-9_]{0,127}',args['key']) or args['key'].upper().startswith('KORIX_') or any(x in args['value'] for x in ['\n','\r','\x00']) or len(args['value'])>4096:raise ValueError('bounded single-line visible environment change required')
    if len(self.entries)>=20:raise RuntimeError('rollback journal bound reached')
    key=args['key'];value=args['value']
    try:
     before=self.observe(key)
     if before==value:return {'accepted':False,'unchanged':True,'pending':len(self.entries),'repair_passed':None}
     self.write(key,value)
     if self.observe(key)!=value:raise RuntimeError('change readback mismatch')
    except Exception:self.stopped=True;raise RuntimeError('change outcome unconfirmed; stop journal') from None
    self.entries.append((key,before,value));return {'accepted':True,'pending':len(self.entries),'repair_passed':None}
   if name=='rollback':
    if args:raise ValueError('rollback accepts no selectors')
    if not self.entries:raise ValueError('no recorded accepted change')
    key,before,value=self.entries[-1]
    try:
     if self.observe(key)!=value:raise RuntimeError('current value drifted; do not overwrite')
     self.write(key,before)
     if self.observe(key)!=before:raise RuntimeError('rollback readback mismatch')
    except Exception:self.stopped=True;raise RuntimeError('rollback refused, drifted or unconfirmed; stop journal') from None
    self.entries.pop();return {'restored_recorded_env':True,'pending':len(self.entries),'repair_passed':None}
   raise ValueError('unknown rollback journal operation')
