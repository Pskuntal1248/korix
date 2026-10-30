"""Scoped source-candidate LIFO undo, not data/image/graph rollback.

Only declared editable files via existing controller tools. Exact complete content
is held in memory, never public telemetry. Every write/rebuild must be confirmed;
unknown outcome stops without retry. Rebuild creates a new candidate image, not a
rollback of an existing image or independent proof of recovered application.
"""
import re,threading
class SourceRollback:
 def __init__(self,channel,catalog,editable_paths,controller_output_bound):
  from .native import catalog_names
  if type(controller_output_bound) is not int or controller_output_bound<16384:raise ValueError('trusted controller output bound at least16384 required')
  if not {'read_source','write_source','rebuild_app'}<=catalog_names(catalog):raise ValueError('explicit source read/write/rebuild tools required')
  if not isinstance(editable_paths,list) or not 1<=len(editable_paths)<=32 or len(set(editable_paths))!=len(editable_paths):raise ValueError('explicit bounded editable scope required')
  for path in editable_paths:
   if not isinstance(path,str) or not re.fullmatch('[A-Za-z0-9_][A-Za-z0-9_./-]{0,199}',path) or any(p in {'','..','.'} for p in path.split('/')):raise ValueError('fixed app-relative editable path required')
  self.channel=channel;self.paths=frozenset(editable_paths);self.entries=[];self.dirty=False;self.stopped=False;self.lock=threading.Lock()
 def call(self,name,args):
  if not isinstance(args,dict):raise ValueError('object arguments required')
  with self.lock:
   if self.stopped:raise RuntimeError('source undo stopped; no automatic recovery')
   if name=='history':
    if args:raise ValueError('no history selectors')
    return {'pending':len(self.entries),'kind':'scoped source candidates only','contents_disclosed':False,'independent_repair_verdict':None}
   if name=='change':
    if set(args)!={'path','content'} or args['path'] not in self.paths or not isinstance(args['content'],str) or len(args['content'].encode())>=16384 or '\x00' in args['content']:raise ValueError('bounded declared complete source edit required')
    if len(self.entries)>=20:raise RuntimeError('source undo inventory exhausted')
    path=args['path'];content=args['content']
    try:
     before=self.read(path)
     if before==content:return {'changed':False,'pending':len(self.entries),'repair_passed':None}
     self.write(path,content)
     if self.read(path)!=content:raise RuntimeError('write readback mismatch')
    except Exception:self.stopped=True;raise RuntimeError('source change unconfirmed; STOP') from None
    self.entries.append((path,before,content));self.dirty=True;return {'changed':True,'pending':len(self.entries),'repair_passed':None}
   if name=='rollback':
    if args or not self.entries:raise ValueError('one pending source edit required')
    path,before,current=self.entries[-1]
    try:
     if self.read(path)!=current:raise RuntimeError('source drift; refuse overwrite')
     self.write(path,before)
     if self.read(path)!=before:raise RuntimeError('undo readback mismatch')
    except Exception:self.stopped=True;raise RuntimeError('source undo unconfirmed; STOP') from None
    self.entries.pop();self.dirty=True;return {'restored_source_candidate':True,'pending':len(self.entries),'requires_rebuild':True,'repair_passed':None}
   if name=='rebuild':
    if args:raise ValueError('fixed app rebuild only')
    try:
     response=self.channel.call('rebuild_app',{})
     if not isinstance(response,dict) or response.get('ok') is not True:raise RuntimeError('rebuild unconfirmed')
    except Exception:self.stopped=True;raise RuntimeError('source rebuild unconfirmed; STOP') from None
    self.dirty=False
    return {'rebuild_accepted':True,'image_rollback':False,'repair_passed':None}
   raise ValueError('unknown source undo operation')
 def read(self,path):
  response=self.channel.call('read_source',{'path':path})
  if not isinstance(response,dict) or response.get('ok') is not True:raise RuntimeError('source read refused')
  raw=response.get('output')
  # gateway source result is raw UTF8. A response at its truncation boundary
  # cannot prove completeness, so do not journal it as an exact original.
  if not isinstance(raw,str) or len(raw.encode())>=16384 or '\x00' in raw or re.search(r'\n\[output truncated at [0-9]+ bytes\]$',raw):raise RuntimeError('complete small source required')
  return raw
 def write(self,path,content):
  response=self.channel.call('write_source',{'path':path,'content':content})
  if not isinstance(response,dict) or response.get('ok') is not True:raise RuntimeError('source write refused or unknown')
