"""Scoped Docker port of Stratus validate/retry/rollback driver control flow.

Source: pinned driver.py mitigation_task_main validate branch. Original graph,
configs and summarizer are reused. Only visible-env rollback is supported;
other mutation catalogs refuse before effects, not fake general rollback.
"""
import argparse,asyncio,json,math,os,time
from .stratus import _run_graph,load_graph,budget_config
from .stratus_summary import summarize,verify as verify_summary
from .stratus_oracle import StatusOracle
from .stratus_http import HTTPOracle
from .rollback import EnvRollback
from .telemetry import ActionTelemetry
from .native import catalog_names
from .control import controller,load_bounded

async def run(channel,task,catalog,source,http_contract,max_steps=20,max_seconds=1800,max_attempts=10,full_client=False,clock=time.monotonic):
 names=catalog_names(catalog)
 allowed={'get_env','set_env','logs','app_status','http_get','submit_diagnosis','submit'}
 if not names<=allowed or not {'get_env','set_env','app_status','http_get','submit_diagnosis','submit'}<=names:raise ValueError('visible-env-only rollback catalog and both stages required')
 if not isinstance(task,str) or not task:raise ValueError('complete operator symptom required')
 if type(max_steps) is not int or not 1<=max_steps<=64 or type(full_client) is not bool:raise ValueError('explicit bounded graph/envelope required')
 if len(task.encode())>(65536 if full_client else 16384):raise ValueError('complete bounded task required')
 verify_summary(source)
 config=budget_config(source)
 if config['retry_mode']!='validate' or type(max_attempts) is not int or not 1<=max_attempts<=config['mitigation_retry_attempts']:raise ValueError('bounded source validate attempts required')
 if type(max_seconds) not in (int,float) or not math.isfinite(max_seconds) or not 0<max_seconds<=1800:raise ValueError('bounded total attempt time required')
 start=clock();deadline=start+max_seconds
 if not math.isfinite(start):raise ValueError('monotonic clock required')
 raw_channel=channel
 class DeadlineChannel:
  def call(self,name,args):
   remaining();response=raw_channel.call(name,args);remaining();return response
 trace=ActionTelemetry(DeadlineChannel(),maximum=1024);journal=EnvRollback(trace,catalog)
 status=StatusOracle(source,trace);http=HTTPOracle(source,trace,http_contract)
 graph=load_graph(source);stages=[];rounds=[];captured={};diagnosis={}
 def remaining():
  now=clock()
  if type(now) not in (int,float) or not math.isfinite(now) or now<start:raise RuntimeError('monotonic clock unavailable; stop')
  left=deadline-now
  if left<=0:raise RuntimeError('shared validate deadline exhausted; stop')
  return left
 def observe():
  values=[]
  for oracle in [status,http]:
   remaining();value=oracle.sample();remaining()
   if value.success is None:raise RuntimeError('validate observation unknown; no retry or rollback')
   values.append(value)
  return all(v.success is True for v in values)
 observe() # Known failing injected app is expected; unknown is not.
 class Diagnosis:
  def call(self,name,args):
   remaining();result=trace.call(name,args)
   if name=='submit_diagnosis' and result.get('ok') is True:diagnosis.update(args=args,receipt=result.get('output',''))
   return result
 stages.append(await asyncio.wait_for(_run_graph(Diagnosis(),task,catalog,source,max_steps,False,full_client,'diagnosis',graph,captured),remaining()))
 remaining();summary=summarize(source,trace,captured['state'],full_client)
 repair_task=task+'\nController-accepted diagnosis (claim, correctness withheld):\n'+json.dumps(diagnosis,separators=(',',':'))+'\nDiagnosis summary (model claim):\n'+summary
 previous=None
 for attempt in range(max_attempts):
  remaining()
  current=repair_task
  if previous is not None:
   reflection=summarize(source,trace,previous,full_client,kind='retry')
   current+='\nPrevious attempt failed fixed public observations. Changes were rolled back.\nReflection (model claim):\n'+reflection
  requested=False;capture={}
  class Mitigation:
   def call(self,name,args):
    nonlocal requested
    remaining()
    if name=='submit':
     if args or requested:raise RuntimeError('one local empty mitigation completion required')
     requested=True
     return {'ok':True,'output':'mitigation attempt completed locally; controller grading not yet submitted'}
    if name=='set_env':
     result=journal.call('change',args)
     return {'ok':True,'output':json.dumps(result,separators=(',',':'))}
    return trace.call(name,args)
  stage=await asyncio.wait_for(_run_graph(Mitigation(),current,catalog,source,max_steps,False,full_client,'repair',graph,capture),remaining())
  if not requested:raise RuntimeError('mitigation ended without completion')
  passed=observe();rounds.append({'attempt':attempt+1,'weak_observations_passed':passed,'pending_changes':len(journal.entries)})
  stages.append(stage)
  if passed or attempt+1==max_attempts:
   remaining();receipt=trace.call('submit',{})
   if receipt.get('ok') is not True:raise RuntimeError('final submission refused; stop')
   return {'agent':'scoped-Stratus-validate-visible-env-port','submitted':True,'repair_passed':None,'attempts':rounds,'stages':stages,'automatic_retry_or_rollback':True,'rollback_scope':'confirmed visible environment only','full_driver_compatibility':False,'scoped_action_telemetry':trace.snapshot()}
  # Match upstream validate ordering: failed observation -> deterministic LIFO
  # rollback -> next run summary/reflection. Unknown rollback never retries.
  while journal.entries:
   remaining();journal.call('rollback',{})
  previous=capture['state']
 raise RuntimeError('validate driver ended without final submission')

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for name in ['source','catalog','http-contract']:p.add_argument('--'+name,required=True)
 p.add_argument('--max-steps',type=int,default=20);p.add_argument('--max-seconds',type=float,default=1800);p.add_argument('--max-attempts',type=int,default=10);a=p.parse_args()
 from .stratus_profile import controls
 bounds=controls(os.environ,a.max_steps,int(a.max_seconds))
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
  result=asyncio.run(run(channel,os.environ.get('KORIX_TASK'),load_bounded(a.catalog),a.source,load_bounded(a.http_contract),bounds['steps'],bounds['seconds'],a.max_attempts,os.environ.get('KORIX_NATIVE_ENVELOPE')=='full-client'))
 print(json.dumps(result,separators=(',',':')))
if __name__=='__main__':main()
