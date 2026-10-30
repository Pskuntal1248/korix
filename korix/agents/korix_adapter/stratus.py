"""Experimental exact-source Stratus BaseAgent graph over scoped native tools.

Not its full driver, telemetry or rollback. Optional weak status preflight only. No shell,
conductor endpoint or hidden evaluator. Step-limit forced submission is refused;
rejected context pairs remain intact. Every inference uses the controller broker.
"""
import argparse,asyncio,hashlib,importlib.util,json,os,sys,types
from pathlib import Path
from .chat_bridge import strict_json
from .control import controller,load_bounded
from .native import catalog_names

EXPECTED={'clients/stratus/stratus_agent/base_agent.py':'19dd59b55e52eab68b04a476ded3d5d3a91c9aa619d5df40d290545c0139b0e2','clients/stratus/stratus_agent/state.py':'7a1d7b6e7d800a2e72b813955525782d359072049c4d05075b090e0cca109093','clients/stratus/tools/stratus_tool_node.py':'7d2017c38a893ad6396d2ff9a5a52247352d6b0651b8041e29c364c76857a695','LICENSE.txt':'c71e7a54574335adc1d33786d46f69350561ad2645444c4a99faea0fde56cfb2'}

BUDGET_CONFIGS={
 'clients/stratus/configs/diagnosis_agent_config.yaml':'387f95c0ff42803cd991615cb4e919850e0a982a3a25047c0120117f38efbf03',
 'clients/stratus/configs/mitigation_agent_config.yaml':'33096fa817cdd648e992fc59e7821983066422b362275a89a4f14dc3fa8dc944',
 'clients/stratus/configs/rollback_agent_config.yaml':'7a217595a91fb848ea5cfa6e26edfb7be927545b47943468961f1de1db86c86b',
}
def budget_config(source):
 import re
 root=Path(source).absolute();values={}
 for rel,digest in BUDGET_CONFIGS.items():
  p=root/rel
  if any(q.is_symlink() for q in [p,*p.parents]) or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:raise ValueError('exact pinned Stratus budget config required')
  fields=dict(re.findall(r'^(max_step|max_retry_attempts|retry_mode): ([a-z0-9]+)$',p.read_text(),re.M))
  values[Path(rel).stem]=fields
 return {'diagnosis_steps':int(values['diagnosis_agent_config']['max_step']),'mitigation_steps':int(values['mitigation_agent_config']['max_step']),'rollback_steps':int(values['rollback_agent_config']['max_step']),'mitigation_retry_attempts':int(values['mitigation_agent_config']['max_retry_attempts']),'retry_mode':values['mitigation_agent_config']['retry_mode']}

def verify(root):
 root=Path(root).absolute()
 for rel,digest in EXPECTED.items():
  p=root/rel
  if any(q.is_symlink() for q in [p,*p.parents]) or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:raise ValueError('exact reviewed Stratus source required')
 return root

def verify_dependencies():
 from importlib.metadata import version
 lock=strict_json(Path(__file__).with_name('stratus_dependencies.json').read_text())
 if not isinstance(lock,dict) or not lock:raise ValueError('fixed dependency inventory required')
 for name,pin in lock.items():
  if version(name)!=pin:raise ValueError('prepared graph dependency version differs from recorded lock')

def load_graph(root):
 verify_dependencies()
 root=verify(root)
 # Fresh process only: install explicit package-local ports before importing
 # the exact reviewed modules. Never import upstream HTTP/submit tooling.
 prefix='clients.stratus'
 if any(n==prefix or n.startswith(prefix+'.') for n in sys.modules):raise ValueError('fresh isolated Stratus process required')
 for name in ['clients','clients.stratus','clients.stratus.stratus_agent','clients.stratus.tools']:
  if name not in sys.modules:
   module=types.ModuleType(name);module.__path__=[];sys.modules[name]=module
 port=types.ModuleType('clients.stratus.tools.submit_tool')
 async def no_manual_submit(*args,**kwargs):raise RuntimeError('upstream forced submission unavailable in scoped port')
 port.manual_submit_tool=no_manual_submit;sys.modules[port.__name__]=port
 for rel in list(EXPECTED)[:3][1:]+[list(EXPECTED)[0]]:
  name=rel[:-3].replace('/','.');spec=importlib.util.spec_from_file_location(name,root/rel);m=importlib.util.module_from_spec(spec);sys.modules[name]=m;spec.loader.exec_module(m)
 return sys.modules['clients.stratus.stratus_agent.base_agent'].BaseAgent

async def _run_graph(channel,task,catalog,source,max_steps=20,status_preflight=False,full_client=False,stage='repair',graph_type=None,state_capture=None,initial_messages=None):
 from langchain_core.messages import AIMessage,HumanMessage,ToolMessage,SystemMessage
 from langchain_core.tools import BaseTool
 from langgraph.types import Command
 from typing import Any
 names=catalog_names(catalog)
 if stage not in {'diagnosis','repair'}:raise ValueError('explicit diagnosis or repair stage required')
 terminal='submit_diagnosis' if stage=='diagnosis' else 'submit'
 if terminal not in names:raise ValueError('stage submission tool required')
 if stage=='diagnosis':
  read_only={'get_alerts','get_service_env','get_service_config','get_metrics','get_traces','get_services','get_operations','get_dependency_graph','benchmark_status','get_env','app_status','app_metrics','logs','http_get','service_status','service_metrics','service_logs','service_http_get','read_source','postgres_lock_status','submit_diagnosis'}
  names=names & read_only
  catalog=[tool for tool in catalog if tool['name'] in names]
 if type(full_client) is not bool:raise ValueError('explicit envelope switch required')
 initial_limit=65536 if full_client else 16384;history_limit=131072 if full_client else 32768
 if type(max_steps) is not int or not 1<=max_steps<=64 or not isinstance(task,str) or not task or len(task.encode())>initial_limit:raise ValueError('bounded full task and graph required')
 if type(status_preflight) is not bool:raise ValueError('explicit preflight switch required')
 preflight=None
 if status_preflight:
  if 'app_status' not in names:raise ValueError('scoped app_status required for weak preflight')
  from .stratus_oracle import StatusOracle
  observation=StatusOracle(source,channel).sample()
  if observation.success is None:raise RuntimeError('weak status preflight unavailable; stop before inference')
  # An injected unhealthy incident is expected. Known unhealthy status is not
  # a preflight failure, independent repair truth or permission for an effect.
  preflight={'available':True,'running_healthy':observation.success,'kind':'weak Docker app status only'}
 reference_budget=budget_config(source)
 max_steps=min(max_steps,reference_budget['diagnosis_steps' if stage=='diagnosis' else 'mitigation_steps'])
 base=graph_type if graph_type is not None else load_graph(source);submitted=False;seen=set()
 class Model:
  def inference(self,*,messages,tools):
   wire=[]
   for m in messages:
    if isinstance(m,SystemMessage):
     if not full_client or wire:raise ValueError('one leading system message requires full-client envelope')
     wire.append({'role':'system','content':m.content})
    elif isinstance(m,HumanMessage):wire.append({'role':'user','content':m.content})
    elif isinstance(m,AIMessage):
     wire.append({'role':'assistant','content':m.content or '', 'tool_calls':[{'id':t['id'],'type':'function','function':{'name':t['name'],'arguments':json.dumps(t['args'],separators=(',',':'))}} for t in m.tool_calls]})
    elif isinstance(m,ToolMessage):wire.append({'role':'tool','content':m.content,'tool_call_id':m.tool_call_id})
    else:raise ValueError('unsupported graph message')
   if len(wire)>2*max_steps+1+(1 if wire and wire[0]['role']=='system' else 0) or len(json.dumps(wire,separators=(',',':')).encode())>history_limit:raise RuntimeError('complete graph history bound reached')
   result=channel.call('llm',{'messages':json.dumps(wire,separators=(',',':'))})
   if not result['ok']:raise RuntimeError('controller inference refused; stop')
   response=strict_json(result.get('output',''))
   if not isinstance(response,dict) or response.get('role')!='assistant' or not isinstance(response.get('tool_calls'),list) or len(response['tool_calls'])!=1:raise ValueError('one native call required')
   call=response['tool_calls'][0];f=call.get('function',{});id=call.get('id')
   if call.get('type')!='function' or not isinstance(id,str) or not 1<=len(id)<=128 or id in seen or f.get('name') not in names or not isinstance(f.get('arguments'),str):raise ValueError('scoped unique native call required')
   args=strict_json(f['arguments'])
   if not isinstance(args,dict) or any(not isinstance(v,str) for v in args.values()):raise ValueError('native string arguments required')
   seen.add(id);return AIMessage(content=response.get('content') or '',tool_calls=[{'id':id,'name':f['name'],'args':args}])
 class ScopedTool(BaseTool):
  channel: Any
  def _run(self,**kwargs):raise RuntimeError('sync execution disabled')
  async def ainvoke(self,call,config=None,**kwargs):
   nonlocal submitted
   args=dict(call['args']);args.pop('state',None)
   result=self.channel.call(self.name,args)
   if not result['ok']:raise RuntimeError('controller action refused; stop')
   output=result.get('output','')
   if not isinstance(output,str) or len(output.encode())>16384:raise RuntimeError('bounded complete tool result required')
   submitted=self.name==terminal
   return Command(update={'submitted':submitted,'messages':[ToolMessage(content=output,tool_call_id=call['id'])]})
 class ScopedGraph(base):
  async def force_submit(self,state):raise RuntimeError('graph step bound reached; no forced submission')
  def _filter_rejected_command_errors(self,messages):return messages
 tools=[ScopedTool(name=t['name'],description=t['description'],channel=channel) for t in catalog]
 graph=ScopedGraph(llm=Model(),max_step=max_steps,sync_tools=[],async_tools=tools,submit_tool=next(t for t in tools if t.name==terminal))
 if initial_messages is not None:
  if not full_client or not isinstance(initial_messages,list) or len(initial_messages)!=2 or not isinstance(initial_messages[0],SystemMessage) or not isinstance(initial_messages[1],HumanMessage):raise ValueError('exact full-client system/user prefix required')
  initial=initial_messages
 else:initial=[HumanMessage(content=task)]
 graph.build_agent();state,events=await graph.arun(initial)
 if state_capture is not None:state_capture['state']=state;state_capture['events']=events
 if not submitted or not state.values.get('submitted'):raise RuntimeError('graph ended without controller-accepted submission')
 return {'agent':'pinned-Stratus-BaseAgent-scoped-port','submitted':True,'repair_passed':None,'events':len(events),'full_driver_compatibility':False,'weak_status_preflight':preflight,'stage':stage}

async def run(channel,task,catalog,source,max_steps=20,status_preflight=False,full_client=False):
 from .telemetry import ActionTelemetry
 trace=ActionTelemetry(channel)
 result=await _run_graph(trace,task,catalog,source,max_steps,status_preflight,full_client)
 result['scoped_action_telemetry']=trace.snapshot()
 return result

async def run_stages(channel,task,catalog,source,max_steps=20,status_preflight=False,full_client=False,summarize_diagnosis=False):
 # One pinned graph class, fresh independent graph/state for each stage. The
 # channel and authoritative aggregate allowance never change between them.
 names=catalog_names(catalog)
 if not {'submit_diagnosis','submit'}<=names:raise ValueError('both scoped stage submissions required')
 if not isinstance(task,str) or not task or len(task.encode())>(65536 if full_client else 16384):raise ValueError('bounded original task required')
 from .telemetry import ActionTelemetry
 trace=ActionTelemetry(channel);channel=trace
 graph_type=load_graph(source)
 record={}
 class DiagnosisChannel:
  def call(self,name,args):
   result=channel.call(name,args)
   if name=='submit_diagnosis' and isinstance(result,dict) and result.get('ok') is True:record.update(args=args,receipt=result.get('output',''))
   return result
 if type(summarize_diagnosis) is not bool:raise ValueError('explicit summary selection required')
 captured={}
 diagnosis=await _run_graph(DiagnosisChannel(),task,catalog,source,max_steps,status_preflight,full_client,'diagnosis',graph_type,captured)
 # Controller retains accepted diagnosis and enforces phase transition. Its
 # correctness is deliberately not supplied by an adapter or hidden evaluator.
 repair_task=task+'\nController-accepted diagnosis submission (authored claims and receipt, not independent truth):\n'+json.dumps(record,separators=(',',':'))
 if summarize_diagnosis:
  from .stratus_summary import summarize
  repair_task+='\nPinned helper diagnosis summary (model claim, not grading truth):\n'+summarize(source,channel,captured['state'],full_client)
 repair=await _run_graph(channel,repair_task,catalog,source,max_steps,False,full_client,'repair',graph_type)
 return {'agent':'pinned-Stratus-two-stage-scoped-port','diagnosis_summary_enabled':summarize_diagnosis,'stages':[diagnosis,repair],'scoped_action_telemetry':trace.snapshot(),'submitted':True,'repair_passed':None,'full_driver_compatibility':False}

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--catalog',required=True);p.add_argument('--source',required=True);p.add_argument('--max-steps',type=int,default=20);p.add_argument('--status-preflight',action='store_true');p.add_argument('--staged',action='store_true');p.add_argument('--diagnosis-summary',action='store_true');a=p.parse_args()
 if a.diagnosis_summary and not a.staged:raise ValueError('diagnosis summary requires staged mode')
 from .stratus_profile import controls
 limits=controls(os.environ,a.max_steps,1800)
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
  kwargs={'summarize_diagnosis':a.diagnosis_summary} if a.staged else {}
  result=asyncio.run(asyncio.wait_for((run_stages if a.staged else run)(channel,os.environ.get('KORIX_TASK'),load_bounded(a.catalog),a.source,limits['steps'],a.status_preflight,os.environ.get('KORIX_NATIVE_ENVELOPE')=='full-client',**kwargs),timeout=limits['seconds']))
 print(json.dumps(result,separators=(',',':')))
if __name__=='__main__':main()
