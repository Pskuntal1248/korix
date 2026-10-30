"""Pinned Stratus capability-preflight logic with explicit claimed model port.

Does not run during import/package preparation. The caller must supply the same
experiment-backed model port used by every stage. No provider SDK or key here.
The controller_preflight port uses fixed controller modes on the same claimed
ledger; offline package preparation does not run those probes.
"""
import ast,contextlib,hashlib,json
from pathlib import Path
SOURCE='clients/stratus/stratus_agent/driver/preflight.py'
SHA='89d68e68cf7a787ad312a197f0512fd9b5edd8241e572d59b55a6387f05b3c6a'
def run(source,backend):
 path=Path(source).absolute()/SOURCE
 if any(p.is_symlink() for p in [path,*path.parents]) or not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest()!=SHA:raise ValueError('exact pinned preflight required')
 tree=ast.parse(path.read_text());wanted={'_tool_call_name','_tool_call_args','validate_preflight_tool_call','run_stratus_preflight'};nodes=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name in wanted]
 if {n.name for n in nodes}!=wanted:raise ValueError('complete preflight function set required')
 from langchain_core.messages import HumanMessage,SystemMessage
 from langchain_core.tools import tool
 @tool('preflight_echo')
 def echo(value:str)->str:
  """Echo only the fixed capability probe value; not an application mutation."""
  return value
 # The original function makes both inference calls. Every call goes through
 # the caller's same claim/settle port; no unaccounted constructor probe.
 class Port:
  def inference(self,*args,**kwargs):return backend.inference(*args,**kwargs)
 scope={'Any':object,'contextlib':contextlib,'json':json,'PREFLIGHT_TOOL_NAME':'preflight_echo','PREFLIGHT_TOOL_VALUE':'ok','SystemMessage':SystemMessage,'HumanMessage':HumanMessage,'preflight_echo':echo,'get_llm_backend_for_agent':lambda:Port()}
 exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-Stratus-preflight','exec'),scope)
 scope['run_stratus_preflight']()
 return {'source':'actual pinned run_stratus_preflight','model_calls':2,'tool_capability_checked':True,'repair_passed':None}

def controller_preflight(source,channel):
 """Actual two-call source probe through fixed scoped controller modes."""
 import types
 from .chat_bridge import strict_json
 class Backend:
  def inference(self,*args,**kwargs):
   mode='text' if args==('say ok',) and kwargs=={'system_prompt':'Reply with exactly ok.'} else 'tool' if not args and set(kwargs)=={'messages','tools'} else None
   if mode is None:raise ValueError('fixed source capability request required')
   response=channel.call('llm',{'preflight':mode})
   if not isinstance(response,dict) or response.get('ok') is not True:raise RuntimeError('preflight reservation/inference refused; STOP')
   message=strict_json(response.get('output',''))
   if not isinstance(message,dict) or message.get('role')!='assistant':raise RuntimeError('complete preflight assistant response required')
   calls=message.get('tool_calls',[])
   if not isinstance(calls,list):raise RuntimeError('preflight tool response required')
   return types.SimpleNamespace(content=message.get('content',''),tool_calls=calls)
 return run(source,Backend())
