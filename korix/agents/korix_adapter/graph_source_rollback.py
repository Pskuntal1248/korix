"""One global undo order across declared graph keys and source candidates.

Rebuild after any accepted graph key change while source edits are pending, and
again after undo, before public observations/retry. No data/image reset.
"""
from .graph_rollback import GraphRollback
from .source_rollback import SourceRollback
class GraphSourceRollback:
 def __init__(self,channel,catalog,paths,bound):
  self.graph=GraphRollback(channel,catalog);self.source=SourceRollback(channel,catalog,paths,bound);self.entries=[];self.stopped=False
 @property
 def dirty(self):return self.source.dirty
 def call(self,name,args):
  if self.stopped:raise RuntimeError('graph/source undo stopped')
  if name=='rollback' and (args or not self.entries):raise ValueError('one pending graph/source change required')
  kind=self.entries[-1] if name=='rollback' else 'source' if name in {'change','rebuild'} else 'graph'
  target=self.source if kind=='source' else self.graph
  try:
   before=len(target.entries);result=target.call(name,args)
   if name=='rollback':self.entries.pop()
   elif len(target.entries)>before:self.entries.append(kind)
   if kind=='graph' and self.source.entries:self.source.dirty=True
   return result
  except Exception:self.stopped=True;raise
