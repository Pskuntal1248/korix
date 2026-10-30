"""Bounded value-free scoped action telemetry. Not Jaeger/Prometheus history.

Wrapper does not infer billing or repair success. No arguments/output/task,
private source, model identity, credentials or hidden verdicts are recorded.
"""
import time,threading,math,re
class ActionTelemetry:
 def __init__(self,channel,clock=time.monotonic,maximum=256):
  if type(maximum) is not int or not 1<=maximum<=1024:raise ValueError('bounded telemetry inventory required')
  self.channel=channel;self.clock=clock;self.maximum=maximum;self.events=[];self.stopped=False;self.lock=threading.Lock()
 def call(self,name,args):
  if not isinstance(name,str) or not re.fullmatch('[a-z][a-z0-9_]{0,62}',name) or not isinstance(args,dict):raise ValueError('fixed tool call required')
  with self.lock:
   if self.stopped:raise RuntimeError('telemetry channel stopped; do not retry')
   if len(self.events)>=self.maximum:self.stopped=True;raise RuntimeError('telemetry bound reached; stop rather than drop effects')
   start=self.clock()
   if type(start) not in (int,float) or not math.isfinite(start):self.stopped=True;raise RuntimeError('monotonic clock unavailable')
   event={'sequence':len(self.events)+1,'tool':name,'status':'unconfirmed','elapsed_seconds':None};self.events.append(event)
   try:
    response=self.channel.call(name,args)
    finish=self.clock()
    if type(finish) not in (int,float) or not math.isfinite(finish) or finish<start:raise RuntimeError('monotonic observation unavailable')
    if not isinstance(response,dict) or type(response.get('ok')) is not bool:raise RuntimeError('controller response unconfirmed')
    event['elapsed_seconds']=finish-start;event['status']='accepted' if response['ok'] else 'refused'
    if not response['ok'] or name=='submit':self.stopped=True
    return response
   except Exception:self.stopped=True;raise RuntimeError('scoped action outcome unconfirmed; stop telemetry channel') from None
 def snapshot(self):
  with self.lock:return {'kind':'local scoped controller action durations only','events':[dict(e) for e in self.events],'stopped':self.stopped,'billing_authority':'controller-only','repair_passed':None}
