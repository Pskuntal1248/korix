"""Exact pinned stage-switch polling through an injected controller observer.

No network URL, conductor import, grader result or model call. Observer must
return a controller-owned stage, never task/model text. Unknown state stops.
This is lifecycle scaffolding, not a new application tool or full source main.
"""
import ast,asyncio,hashlib,logging,math,time,types
from pathlib import Path
from .stratus_driver import DRIVER,SHA
STAGES={'setup','diagnosis','mitigation','done'}
def load(source,observe,clock=time.monotonic,sleep=asyncio.sleep):
 path=Path(source).absolute()/DRIVER
 if not callable(observe) or any(p.is_symlink() for p in [path,*path.parents]) or not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest()!=SHA:raise ValueError('exact driver and controller stage observer required')
 nodes=[n for n in ast.parse(path.read_text()).body if isinstance(n,ast.AsyncFunctionDef) and n.name=='wait_for_stage_switch']
 if len(nodes)!=1:raise ValueError('exact source stage polling required')
 last=[None]
 def stage():
  value=observe()
  if value not in STAGES:raise RuntimeError('controller stage unknown; STOP')
  rank={'setup':0,'diagnosis':1,'mitigation':2,'done':3}
  if last[0] is not None and rank[value]<rank[last[0]]:raise RuntimeError('controller stage regressed; STOP')
  last[0]=value
  return value
 scope={'time':types.SimpleNamespace(monotonic=clock),'asyncio':types.SimpleNamespace(sleep=sleep),'get_benchmark_status':stage,'logger':logging.getLogger('korix.scoped-lifecycle')}
 exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-wait-for-stage-switch','exec'),scope)
 async def wait(current_stage,target_stages,timeout,poll_interval=1.):
  if current_stage not in STAGES or not isinstance(target_stages,set) or not target_stages or not target_stages<=STAGES or any(type(v) not in (int,float) or not math.isfinite(v) or v<=0 for v in [timeout,poll_interval]) or timeout>300 or poll_interval>60:raise ValueError('explicit bounded controller lifecycle policy required')
  return await scope['wait_for_stage_switch'](current_stage=current_stage,target_stages=target_stages,timeout=timeout,poll_interval=poll_interval)
 return wait

def controller_observer(channel):
 from .chat_bridge import strict_json
 def observe():
  result=channel.call('benchmark_status',{})
  if not isinstance(result,dict) or result.get('ok') is not True:raise RuntimeError('controller stage refused; STOP')
  raw=result.get('output')
  if not isinstance(raw,str) or len(raw.encode())>128:raise RuntimeError('bounded stage receipt required')
  receipt=strict_json(raw)
  if not isinstance(receipt,dict) or set(receipt)!={'stage'} or receipt['stage'] not in STAGES:raise RuntimeError('known stage-only receipt required')
  return receipt['stage']
 return observe
