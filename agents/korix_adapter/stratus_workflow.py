"""Explicit scoped mode1 Stratus workflow, not the upstream full driver.

Operator-fixed weak status/numeric observations surround fresh diagnosis/repair
stages. They never grade, retry, reset, roll back or infer hidden repair truth.
Every observation/model/action shares one controller channel and allowance.
"""
import argparse,asyncio,json,math,os,time
from .control import controller,load_bounded
from .native import catalog_names
from .stratus_oracle import StatusOracle
from .stratus_metrics import MetricsOracle
from .telemetry import ActionTelemetry

async def run(channel,task,catalog,source,max_steps=20,max_seconds=1800,thresholds=None,sustained_seconds=0,full_client=False,clock=time.monotonic,sleep=time.sleep,service=None,http_contract=None):
 if type(max_seconds) not in (int,float) or not math.isfinite(max_seconds) or not 0<max_seconds<=1800:raise ValueError('explicit bounded workflow time required')
 if type(sustained_seconds) not in (int,float) or not math.isfinite(sustained_seconds) or not 0<=sustained_seconds<=30:raise ValueError('bounded operator observation window required')
 status_tool='service_status' if service is not None else 'app_status'
 metrics_tool='service_metrics' if service is not None else 'app_metrics'
 if not {status_tool,'submit_diagnosis','submit'}<=catalog_names(catalog):raise ValueError('fixed scoped status and both stage submissions required')
 if thresholds is not None and metrics_tool not in catalog_names(catalog):raise ValueError('numeric observations require fixed scoped metrics')
 if http_contract is not None and ('service_http_get' if service is not None else 'http_get') not in catalog_names(catalog):raise ValueError('fixed scoped HTTP observation required')
 trace=ActionTelemetry(channel);start=clock();deadline=start+max_seconds
 if not math.isfinite(start):raise ValueError('monotonic clock required')
 status=StatusOracle(source,trace,status_tool,[service] if service is not None else None,clock=clock,sleep=sleep)
 metrics=MetricsOracle(source,trace,thresholds,service,clock=clock,sleep=sleep) if thresholds is not None else None
 from .stratus_http import HTTPOracle
 http=HTTPOracle(source,trace,http_contract,service,clock,sleep) if http_contract is not None else None
 def wire(result):return {'success':result.success,'independent_repair_verdict':None}
 # Known unhealthy preflight is expected after incident injection. Unknown
 # evidence stops before inference. It is never converted to healthy.
 before=status.sample()
 if before.success is None:raise RuntimeError('preflight observation unknown; workflow stopped')
 numeric_before=metrics.sample() if metrics else None
 if numeric_before is not None and numeric_before.success is None:raise RuntimeError('numeric preflight unknown; workflow stopped')
 http_before=http.sample() if http else None
 if http_before is not None and http_before.success is None:raise RuntimeError('HTTP preflight unknown; workflow stopped')
 remaining=deadline-clock()
 if remaining<=0:raise RuntimeError('workflow deadline exhausted before inference')
 from .stratus import run_stages
 postflight={}
 class CompletionChannel:
  def call(self,name,args):
   if name=='submit':
    # Controller terminal submit closes the stream. Observe before forwarding
    # that terminal call, never dispatch tools on a closed submitted channel.
    if 'status' in postflight:raise RuntimeError('duplicate final submission')
    if deadline-clock()<=0:raise RuntimeError('workflow deadline exhausted before postflight')
    postflight['status']=status.validate(deadline,sustained_seconds)
    if metrics and postflight['status'].success is not None:postflight['metrics']=metrics.validate(deadline,sustained_seconds)
    if http and postflight['status'].success is not None and (not metrics or postflight.get('metrics').success is not None):postflight['http']=http.validate(deadline,sustained_seconds)
    if any(result.success is None for result in postflight.values()):raise RuntimeError('postflight observation unknown; workflow stopped before terminal submission')
   return trace.call(name,args)
 stages=await asyncio.wait_for(run_stages(CompletionChannel(),task,catalog,source,max_steps,False,full_client),timeout=remaining)
 if 'status' not in postflight:raise RuntimeError('workflow completed without final submission boundary')
 after=postflight['status'];numeric_after=postflight.get('metrics')
 return {'agent':'scoped-Stratus-mode1-workflow','stages':stages['stages'],'submitted':True,'weak_preflight':wire(before),'weak_postflight':wire(after),'weak_http_preflight':wire(http_before) if http_before is not None else None,'weak_http_postflight':wire(postflight['http']) if 'http' in postflight else None,'weak_numeric_preflight':wire(numeric_before) if numeric_before is not None else None,'weak_numeric_postflight':wire(numeric_after) if numeric_after is not None else None,'scoped_action_telemetry':trace.snapshot(),'repair_passed':None,'full_driver_compatibility':False,'automatic_retry_or_rollback':False,'observation_scope':'declared-service' if service is not None else 'single-app'}

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['catalog','source']:p.add_argument('--'+key,required=True)
 p.add_argument('--http-contract');p.add_argument('--service');p.add_argument('--max-steps',type=int,default=20);p.add_argument('--max-seconds',type=float,default=1800);p.add_argument('--thresholds');p.add_argument('--sustained-seconds',type=float,default=0);a=p.parse_args()
 from .stratus_profile import controls
 limits=controls(os.environ,a.max_steps,int(a.max_seconds))
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
  result=asyncio.run(run(channel,os.environ.get('KORIX_TASK'),load_bounded(a.catalog),a.source,limits['steps'],limits['seconds'],load_bounded(a.thresholds) if a.thresholds else None,a.sustained_seconds,os.environ.get('KORIX_NATIVE_ENVELOPE')=='full-client',service=a.service,http_contract=load_bounded(a.http_contract) if a.http_contract else None))
 print(json.dumps(result,separators=(',',':')))
if __name__=='__main__':
 try:main()
 except (ValueError,RuntimeError,OSError,KeyError,TimeoutError):raise SystemExit('Scoped Stratus workflow stopped; no repair verdict inferred.')
