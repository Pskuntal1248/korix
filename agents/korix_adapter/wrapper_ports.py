"""Pinned Claude/Cursor pure wrapper ports, without vendor execution.

Extract only reviewed parsing/accounting methods from licensed source. Install,
subprocess, environment auth, upstream HTTP and filesystem discovery do not run.
"""
import ast,json,logging
from pathlib import Path
from .wrapper_bundle import verify
from .harness import Harness

def methods(source,family,class_name,names,scope):
 source=Path(source);verify(source)
 tree=ast.parse((source/'clients'/family/(family+'_agent.py')).read_text())
 cls=next(n for n in tree.body if isinstance(n,ast.ClassDef) and n.name==class_name)
 selected=[n for n in cls.body if isinstance(n,ast.FunctionDef) and n.name in names]
 if {n.name for n in selected}!=set(names):raise ValueError('pinned wrapper methods missing')
 reduced=ast.ClassDef(name=class_name,bases=[],keywords=[],body=selected,decorator_list=[])
 exec(compile(ast.fix_missing_locations(ast.Module(body=[reduced],type_ignores=[])),'pinned-pure-wrapper-port','exec'),scope)
 return scope[class_name]

class ClaudeUsage:
 def __init__(self,source):
  self.harness=Harness(source,'opaque-wrapper-port')
  token=self.harness.modules['token_usage'];self.token=token
  # Filesystem access is replaced by an in-memory bounded transcript port.
  self.records={};owner=self
  class Session:
   def glob(self,pattern):
    if pattern!='*.jsonl':raise ValueError('unexpected parser glob')
    return sorted(owner.records)
  scope={name:getattr(token,name) for name in ['aggregate_usage','sum_counts','token_count','usage_metrics']}
  scope.update({'Path':Path,'logger':logging.getLogger(__name__),'read_jsonl':lambda p:owner.records[p]})
  cls=methods(source,'claudecode','ClaudeCodeAgent',{'get_usage_metrics'},scope)
  self.parser=cls();self.parser._get_session_dir=lambda:Session()
 def usage(self,events):
  from .jev import bounded
  events=bounded(events,131072)
  if not isinstance(events,list) or len(events)>1000:raise ValueError('bounded Claude transcript events required')
  clean=[]
  for event in events:
   if not isinstance(event,dict):raise ValueError('event object required')
   message=event.get('message')
   if event.get('type')=='assistant' and isinstance(message,dict) and isinstance(message.get('usage'),dict):
    if not isinstance(message.get('id'),str) or not 1<=len(message['id'])<=128:raise ValueError('stable bounded message identity required')
    usage=message['usage']
    for field in ['input_tokens','output_tokens','cache_read_input_tokens','cache_creation_input_tokens']:
     value=usage.get(field)
     if value is not None and (type(value) is not int or not 0<=value<=2**53-1):raise ValueError('reported nonnegative or unknown tokens required')
    clean.append(event)
  self.records={'transcript.jsonl':clean}
  # Actual upstream dedup logic keeps each message's last cumulative update.
  partial=self.parser.get_usage_metrics()
  latest={e['message']['id']:e['message']['usage'] for e in clean}
  records=[]
  for id,usage in latest.items():
   input_fields=['input_tokens','cache_read_input_tokens','cache_creation_input_tokens']
   inclusive=sum(usage[k] for k in input_fields) if all(usage.get(k) is not None for k in input_fields) else None
   records.append({'call_id':id,'input_tokens':inclusive,'output_tokens':usage.get('output_tokens'),'cached_input_tokens':usage.get('cache_read_input_tokens'),'cache_creation_input_tokens':usage.get('cache_creation_input_tokens')})
  result=self.harness.usage(records)
  result['upstream_known_subtotals']=partial
  result['note']='Actual pinned last-update dedup; incomplete inclusive counts remain unknown. Client report never settles controller billing.'
  return result

class CursorResult:
 def __init__(self,source):
  from .harness import load
  token=load(source)['token_usage'];scope={'Path':Path,'json':json,'usage_metrics':token.usage_metrics}
  cls=methods(source,'cursor','CursorAgent',{'get_usage_metrics','result_text','output_path'},scope)
  self.parser=cls();self.source=Path(source)
 def parse(self,raw):
  from .chat_bridge import strict_json
  if not isinstance(raw,str) or len(raw.encode())>65536:raise ValueError('bounded Cursor output required')
  data=strict_json(raw)
  if not isinstance(data,dict) or (data.get('result') is not None and not isinstance(data['result'],str)):raise ValueError('Cursor result text required')
  class Output:
   def exists(self):return True
   def read_text(self):return raw
  # Subclass property cannot be assigned; its parent log path is a pure port.
  class LogDir:
   def __truediv__(self,name):
    if name!=self_name:raise ValueError('unexpected output file')
    return Output()
  self_name=None
  # Use the actual pinned property's filename rather than guessing it.
  tree=ast.parse((self.source/'clients/cursor/cursor_agent.py').read_text())
  cls=next(n for n in tree.body if isinstance(n,ast.ClassDef) and n.name=='CursorAgent')
  assignment=next(n for n in cls.body if isinstance(n,ast.Assign) and any(isinstance(t,ast.Name) and t.id=='_OUTPUT_FILENAME' for t in n.targets))
  self_name=ast.literal_eval(assignment.value);self.parser._OUTPUT_FILENAME=self_name;self.parser.logs_dir=LogDir()
  return {'result':self.parser.result_text(),'client_reported':self.parser.get_usage_metrics(),'billing_authority':'controller-only','note':'Cursor upstream reports unknown token usage; successful text is not a repair verdict.'}
