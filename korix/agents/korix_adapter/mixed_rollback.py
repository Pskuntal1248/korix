"""One LIFO journal for explicit visible-env and small source candidate changes.

No image/data/graph baseline reset. Environment recreation can discard a source
candidate deployment, so after any undo sequence containing source changes the
caller must rebuild from the restored candidate before retrying. Unknown effect
latches the whole journal, not merely one component.
"""
from .rollback import EnvRollback
from .source_rollback import SourceRollback
class MixedRollback:
 def __init__(self,channel,catalog,editable_paths,output_bound):
  self.env=EnvRollback(channel,catalog);self.source=SourceRollback(channel,catalog,editable_paths,output_bound);self.entries=[];self.stopped=False
 @property
 def dirty(self):return self.source.dirty
 def call(self,name,args):
  if self.stopped:raise RuntimeError('mixed undo stopped; no retry')
  if name=='history':
   if args:raise ValueError('no selectors')
   return {'pending':len(self.entries),'contents_disclosed':False}
  if name not in {'change_env','change_source','rollback','rebuild'}:raise ValueError('fixed mixed journal operation required')
  if name=='rollback' and (args or not self.entries):raise ValueError('one pending mixed change required')
  kind=self.entries[-1] if name=='rollback' else 'env' if name=='change_env' else 'source'
  target=self.env if kind=='env' else self.source
  operation='change' if name.startswith('change_') else name
  try:
   before=len(target.entries);result=target.call(operation,args)
   if name.startswith('change_') and len(target.entries)>before:
    self.entries.append(kind)
    if kind=='env' and self.source.entries:self.source.dirty=True
   elif name=='rollback':
    self.entries.pop()
    if kind=='env' and self.source.entries:self.source.dirty=True
   elif name=='rebuild':self.source.dirty=False
   return result
  except Exception:
   self.stopped=True
   raise
