"""Experimental exact-source Stratus BaseAgent graph over scoped native tools.

Not its full driver, weak oracles, telemetry, rollback or preflight. No shell,
conductor endpoint or hidden evaluator. Step-limit forced submission is refused;
rejected context pairs remain intact. Every inference uses the controller broker.
"""
import argparse,asyncio,hashlib,importlib.util,json,os,sys,types
from pathlib import Path
from .chat_bridge import strict_json
from .control import controller,load_bounded
from .native import catalog_names

EXPECTED={'clients/stratus/stratus_agent/base_agent.py':'19dd59b55e52eab68b04a476ded3d5d3a91c9aa619d5df40d290545c0139b0e2','clients/stratus/stratus_agent/state.py':'7a1d7b6e7d800a2e72b813955525782d359072049c4d05075b090e0cca109093','clients/stratus/tools/stratus_tool_node.py':'7d2017c38a893ad6396d2ff9a5a52247352d6b0651b8041e29c364c76857a695','LICENSE.txt':'c71e7a54574335adc1d33786d46f69350561ad2645444c4a99faea0fde56cfb2'}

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

async def run(channel,task,catalog,source,max_steps=20):
 from langchain_core.messages import AIMessage,HumanMessage,ToolMessage
 from langchain_core.tools import BaseTool
 from langgraph.types import Command
 from typing import Any
 names=catalog_names(catalog)
 if type(max_steps) is not int or not 1<=max_steps<=64 or not isinstance(task,str) or not task or len(task.encode())>16384:raise ValueError('bounded full task and graph required')
 base=load_graph(source);submitted=False;seen=set()
 class Model:
  def inference(self,*,messages,tools):
   wire=[]
   for m in messages:
    if isinstance(m,HumanMessage):wire.append({'role':'user','content':m.content})
    elif isinstance(m,AIMessage):
     wire.append({'role':'assistant','content':m.content or '', 'tool_calls':[{'id':t['id'],'type':'function','function':{'name':t['name'],'arguments':json.dumps(t['args'],separators=(',',':'))}} for t in m.tool_calls]})
    elif isinstance(m,ToolMessage):wire.append({'role':'tool','content':m.content,'tool_call_id':m.tool_call_id})
    else:raise ValueError('unsupported graph message')
   if len(wire)>31 or len(json.dumps(wire,separators=(',',':')).encode())>32768:raise RuntimeError('complete graph history bound reached')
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
   submitted=self.name=='submit'
   return Command(update={'submitted':submitted,'messages':[ToolMessage(content=output,tool_call_id=call['id'])]})
 class ScopedGraph(base):
  async def force_submit(self,state):raise RuntimeError('graph step bound reached; no forced submission')
  def _filter_rejected_command_errors(self,messages):return messages
 tools=[ScopedTool(name=t['name'],description=t['description'],channel=channel) for t in catalog]
 graph=ScopedGraph(llm=Model(),max_step=max_steps,sync_tools=[],async_tools=tools,submit_tool=next(t for t in tools if t.name=='submit'))
 graph.build_agent();state,events=await graph.arun([HumanMessage(content=task)])
 if not submitted or not state.values.get('submitted'):raise RuntimeError('graph ended without controller-accepted submission')
 return {'agent':'pinned-Stratus-BaseAgent-scoped-port','submitted':True,'repair_passed':None,'events':len(events),'full_driver_compatibility':False}

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--catalog',required=True);p.add_argument('--source',required=True);p.add_argument('--max-steps',type=int,default=20);a=p.parse_args()
 from .stratus_profile import controls
 limits=controls(os.environ,a.max_steps,1800)
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:result=asyncio.run(asyncio.wait_for(run(channel,os.environ.get('KORIX_TASK'),load_bounded(a.catalog),a.source,limits['steps']),timeout=limits['seconds']))
 print(json.dumps(result,separators=(',',':')))
if __name__=='__main__':main()
