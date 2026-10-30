"""Pinned generate_run_summary helper with controller-only inference.

No upstream backend import, hidden grader, external route or unaccounted call.
The original helper/prompt are reused. Its system/human messages are serialized
as an explicit prompt envelope for Korix's text-only helper transport.
"""
import ast,hashlib,json,logging,types
from pathlib import Path
from .chat_bridge import strict_json
HASHES={
 'clients/stratus/stratus_agent/mitigation_agent.py':'d94e3369ba1f7b08d5c707ef2f99af3c33da55791425cd42e80e21a6da646ab1',
 'clients/stratus/configs/llm_summarization_prompt.yaml':'741912f6cfea4d9561bd1161e3c11789c6fbd52ea2d89150d117e4c8f1a4d294',
 'clients/stratus/configs/diagnosis_agent_prompts.yaml':'4d9de6d6c4c62a2280ec2dbb4cc73dc35c9404df3cb132099ca454f64294b5a2',
}
def verify(source):
 root=Path(source).absolute()
 for name,digest in HASHES.items():
  p=root/name
  if any(q.is_symlink() for q in [p,*p.parents]) or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:raise ValueError('exact pinned summary source required')
 return root

def summarize(source,channel,last_state,full_client=False,kind="diagnosis"):
 from langchain_core.messages import SystemMessage,HumanMessage
 root=verify(source)
 import yaml
 if kind not in {'diagnosis','retry'}:raise ValueError('fixed summary kind required')
 promptfile='diagnosis_agent_prompts.yaml' if kind=='diagnosis' else 'llm_summarization_prompt.yaml'
 prompts=yaml.safe_load((root/'clients/stratus/configs'/promptfile).read_text())
 prompt=prompts['diagnosis_summary_prompt' if kind=='diagnosis' else 'mitigation_retry_prompt']
 class Backend:
  def inference(self,messages,usage_type=None):
   if usage_type!='summary':raise ValueError('fixed summary usage required')
   wire=[]
   for message in messages:
    if not isinstance(message,(SystemMessage,HumanMessage)) or not isinstance(message.content,str):raise ValueError('complete summary message required')
    wire.append({'role':'system' if isinstance(message,SystemMessage) else 'user','content':message.content})
   raw=json.dumps({'purpose':'Stratus '+kind+' summary','messages':wire},separators=(',',':'))
   if len(raw.encode())>(131072 if full_client else 32768):raise RuntimeError('complete summary context exceeds controller helper bound')
   response=channel.call('llm',{'prompt':raw})
   if not isinstance(response,dict) or response.get('ok') is not True:raise RuntimeError('summary inference refused; stop without retry')
   output=response.get('output')
   if not isinstance(output,str) or not output or len(output.encode())>16384:raise RuntimeError('complete bounded summary required')
   return types.SimpleNamespace(content=output)
 tree=ast.parse((root/'clients/stratus/stratus_agent/mitigation_agent.py').read_text())
 funcs=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='generate_run_summary']
 if len(funcs)!=1:raise ValueError('pinned summary helper missing')
 scope={'StateSnapshot':object,'SystemMessage':SystemMessage,'HumanMessage':HumanMessage,'get_llm_backend_for_agent':lambda:Backend(),'logger':logging.getLogger('korix.scoped-summary')}
 exec(compile(ast.Module(body=funcs,type_ignores=[]),'pinned-generate-run-summary','exec'),scope)
 return scope['generate_run_summary'](last_state,prompt)
