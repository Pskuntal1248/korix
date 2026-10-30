"""Operator-fixed HTTP weak observation through scoped controller tools.

Not a hidden grader, load generator, arbitrary HTTP client or full Stratus
workload oracle. Only an explicitly disclosed GET contract is checked. Missing,
truncated or malformed observations are unknown. No retry after unknown.
"""
import math,re,time
from urllib.parse import urlsplit
from .chat_bridge import strict_json
from .stratus_oracle import result_type

class HTTPOracle:
 def __init__(self,source,channel,contract,service=None,clock=time.monotonic,sleep=time.sleep):
  if not isinstance(contract,dict) or set(contract)-{'path','status','body_contains'} or not {'path','status'}<=set(contract):raise ValueError('explicit fixed HTTP contract required')
  path=contract['path']
  if not isinstance(path,str) or not 1<=len(path.encode())<=2048 or not path.startswith('/') or path.startswith('//') or any(c in path for c in '\r\n\x00'):raise ValueError('bounded app-relative path required')
  try:url=urlsplit(path)
  except ValueError:raise ValueError('invalid app-relative path') from None
  if url.scheme or url.netloc or url.fragment:raise ValueError('no host, redirect or fragment selector')
  if type(contract['status']) is not int or not 100<=contract['status']<=599:raise ValueError('explicit HTTP status required')
  if 'body_contains' in contract and (not isinstance(contract['body_contains'],str) or not 1<=len(contract['body_contains'].encode())<=4096):raise ValueError('bounded public body expectation required')
  if service is not None and (not isinstance(service,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',service)):raise ValueError('fixed declared service required')
  self.Result=result_type(source);self.channel=channel;self.contract=dict(contract);self.service=service;self.clock=clock;self.sleep=sleep;self.stopped=False
 def sample(self):
  if self.stopped:return self.Result(None,['HTTP observation stopped after unknown evidence'])
  try:
   args={'path':self.contract['path']}
   if self.service is not None:args['service']=self.service
   response=self.channel.call('service_http_get' if self.service is not None else 'http_get',args)
   if not isinstance(response,dict) or response.get('ok') is not True:raise ValueError('observation refused')
   raw=response.get('output')
   if not isinstance(raw,str) or len(raw.encode())>16384:raise ValueError('bounded complete response required')
   result=strict_json(raw)
   if isinstance(result,dict) and set(result)=={'kind','reason','running','state','exit_code'}:
    if result['kind']!='app_state' or result['reason']!='app_not_running' or result['running'] is not False or result['state'] not in {'exited','dead'} or type(result['exit_code']) is not int or not 0<=result['exit_code']<=255:raise ValueError('known stopped app shape required')
    return self.Result(False,['Current owned application is not running; no HTTP response observed'])
   if not isinstance(result,dict) or set(result)!={'status','body','truncated'} or type(result['status']) is not int or not 100<=result['status']<=599 or not isinstance(result['body'],str) or type(result['truncated']) is not bool or result['truncated'] or len(result['body'].encode())>8192:raise ValueError('complete known HTTP observation required')
   issues=[]
   if result['status']!=self.contract['status']:issues.append('HTTP status differs from explicit public contract')
   if 'body_contains' in self.contract and self.contract['body_contains'] not in result['body']:issues.append('HTTP body differs from explicit public contract')
   return self.Result(not issues,issues)
  except Exception:
   self.stopped=True;return self.Result(None,['Scoped HTTP observation unavailable, truncated or malformed'])
 def validate(self,deadline,sustained_seconds=0,poll_seconds=1):
  if any(type(v) not in (int,float) or not math.isfinite(v) for v in [deadline,sustained_seconds,poll_seconds]) or not 0<=sustained_seconds<=30 or not 0<poll_seconds<=60:raise ValueError('bounded finite observation window required')
  first=None
  while self.clock()<deadline:
   result=self.sample();now=self.clock()
   if now>=deadline:self.stopped=True;return self.Result(None,['Weak HTTP observation deadline exhausted'])
   if result.success is not True:return result
   if first is None:first=now
   if now-first>=sustained_seconds:return result
   self.sleep(min(poll_seconds,max(0.,deadline-now)))
  self.stopped=True;return self.Result(None,['Weak HTTP observation deadline exhausted'])
