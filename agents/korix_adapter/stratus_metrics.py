"""Bounded Docker numeric weak oracle, not Prometheus/Jaeger or workload truth.

Thresholds are operator configuration, never inferred from hidden fault data.
Every observation traverses the existing scoped controller, consuming its steps.
No averaging away failures, extra model calls, rollback or submit side effects.
"""
import math,time,re
from .stratus_oracle import result_type
from .chat_bridge import strict_json
FIELDS={'cpu_percent','memory_usage_bytes','processes_and_threads'}
class MetricsOracle:
 def __init__(self,source,channel,thresholds,service=None,clock=time.monotonic,sleep=time.sleep):
  if not isinstance(thresholds,dict) or not thresholds or set(thresholds)-FIELDS:raise ValueError('explicit supported numeric thresholds required')
  if any(type(v) not in (int,float) or not math.isfinite(v) or v<0 for v in thresholds.values()):raise ValueError('finite nonnegative thresholds required')
  if service is not None and (not isinstance(service,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',service)):raise ValueError('fixed scoped service required')
  self.Result=result_type(source);self.channel=channel;self.thresholds=dict(thresholds);self.service=service;self.clock=clock;self.sleep=sleep;self.stopped=False
 def sample(self):
  if self.stopped:return self.Result(None,['Scoped numeric observation stopped after unknown evidence'])
  try:
   response=self.channel.call('service_metrics' if self.service else 'app_metrics',{'service':self.service} if self.service else {})
   if not isinstance(response,dict) or response.get('ok') is not True:raise ValueError('refused metrics')
   raw=response.get('output')
   if not isinstance(raw,str) or len(raw.encode())>16384:raise ValueError('bounded complete metrics required')
   values=strict_json(raw)
   if not isinstance(values,dict):raise ValueError('numeric sample required')
   issues=[]
   for field,ceiling in self.thresholds.items():
    value=values.get(field)
    if type(value) not in (int,float) or not math.isfinite(value) or value<0:raise ValueError('known finite sample required')
    if value>ceiling:issues.append(field+' exceeds explicit ceiling')
   return self.Result(not issues,issues)
  except Exception:
   self.stopped=True;return self.Result(None,['Scoped numeric metrics unavailable or malformed'])
 def validate(self,deadline,sustained_seconds=0,poll_seconds=1):
  if any(type(v) not in (int,float) or not math.isfinite(v) for v in [deadline,sustained_seconds,poll_seconds]) or not 0<=sustained_seconds<=30 or not 0<poll_seconds<=60:raise ValueError('explicit finite observation window required')
  first=None
  while self.clock()<deadline:
   result=self.sample();now=self.clock()
   if now>=deadline:self.stopped=True;return self.Result(None,['Weak numeric observation deadline exhausted'])
   if result.success is not True:return result
   if first is None:first=now
   if now-first>=sustained_seconds:return result
   self.sleep(min(poll_seconds,max(0.,deadline-now)))
  self.stopped=True;return self.Result(None,['Weak numeric observation deadline exhausted'])
