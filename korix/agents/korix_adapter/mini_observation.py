"""Fixed mini-SRE weak observations around the actual upstream loop.

These are shared-budget observations, not independent repair verdicts. Unknown
pre/postflight stops before another effect; a known failure may still submit
for independent grading. No retry or rollback is implied.
"""
import time,math,re
from .native import catalog_names
from .stratus_oracle import StatusOracle
from .stratus_http import HTTPOracle
from .telemetry import ActionTelemetry

class MiniObservation:
 def __init__(self,channel,source,tools,deadline,http_contract=None,service=None,clock=time.monotonic):
  if type(deadline) not in (int,float) or not math.isfinite(deadline):raise ValueError('finite attempt deadline required')
  if service is not None and (not isinstance(service,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',service)):raise ValueError('fixed declared service required')
  names=catalog_names(tools)
  if not {'service_status' if service else 'app_status','submit'}<=names:raise ValueError('declared status and final submission required')
  if http_contract is not None and ('service_http_get' if service else 'http_get') not in names:raise ValueError('declared HTTP observation required')
  self.trace=ActionTelemetry(channel,maximum=1024);self.deadline=deadline;self.clock=clock;self.stopped=False;self.finished=False;self.results={}
  self.status=StatusOracle(source,self.trace,'service_status' if service else 'app_status',[service] if service else None,clock=clock)
  self.http=HTTPOracle(source,self.trace,http_contract,service,clock) if http_contract is not None else None
 def check(self):
  now=self.clock()
  if self.stopped or type(now) not in (int,float) or not math.isfinite(now) or now>=self.deadline:self.stopped=True;raise RuntimeError('mini observation deadline or STOP')
 def observe(self,stage):
  self.check()
  results={'status':self.status.sample()}
  if results['status'].success is not None and self.http is not None:results['http']=self.http.sample()
  self.results[stage]={name:result.success for name,result in results.items()}
  self.check()
  if any(result.success is None for result in results.values()):self.stopped=True;raise RuntimeError('mini weak observation unknown; STOP')
 def call(self,name,args):
  self.check()
  if self.finished:raise RuntimeError('mini observation channel closed')
  if name=='submit':self.observe('postflight')
  try:result=self.trace.call(name,args)
  except Exception:self.stopped=True;raise
  self.check()
  if not isinstance(result,dict) or result.get('ok') is not True:self.stopped=True
  if name=='submit':self.finished=True
  return result
 def snapshot(self):return {'weak_observations':self.results,'repair_passed':None,'scoped_action_telemetry':self.trace.snapshot()}
