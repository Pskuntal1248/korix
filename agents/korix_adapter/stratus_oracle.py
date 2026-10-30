"""Docker-native weak status oracle with actual pinned OracleResult semantics.

No Prometheus/Jaeger/workload or independent evaluation truth is inferred.
Unavailable/malformed evidence is unknown, not passing. Advice cannot submit.
"""
import ast,hashlib,json,time
from pathlib import Path
from .chat_bridge import strict_json
SHA='236c9b52de99882e798b52bb6bc7aa3912d31ee955aa30e66e4df865e2b566da'

def result_type(source):
 p=Path(source).absolute()/'clients/stratus/weak_oracles/base_oracle.py'
 if any(x.is_symlink() for x in [p,*p.parents]) or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=SHA:raise ValueError('exact pinned oracle source required')
 tree=ast.parse(p.read_text());nodes=[n for n in tree.body if isinstance(n,ast.ClassDef) and n.name=='OracleResult']
 if len(nodes)!=1:raise ValueError('pinned result class missing')
 scope={};exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-oracle-result','exec'),scope);return scope['OracleResult']

class StatusOracle:
 def __init__(self,source,channel,tool='app_status',services=None,clock=time.monotonic,sleep=time.sleep):
  if tool not in {'app_status','service_status'}:raise ValueError('fixed status observation tool required')
  self.Result=result_type(source);self.channel=channel;self.tool=tool;self.services=tuple(services or []);self.clock=clock;self.sleep=sleep;self.stopped=False
  import re
  if tool=='service_status' and (not self.services or len(self.services)>16 or any(not isinstance(x,str) or not re.fullmatch('[a-z0-9][a-z0-9_-]{0,62}',x) for x in self.services) or len(set(self.services))!=len(self.services)):raise ValueError('fixed scoped service IDs required')
  if tool=='app_status' and self.services:raise ValueError('single app status has no selectors')
 def sample(self):
  if self.stopped:return self.Result(None,['Scoped status observation stopped after unknown evidence'])
  issues=[]
  for service in self.services or ['app']:
   try:
    response=self.channel.call(self.tool,{'service':service} if self.services else {})
    if not isinstance(response,dict) or response.get('ok') is not True:raise ValueError('refused')
    raw=response.get('output','')
    if not isinstance(raw,str) or len(raw.encode())>16384:raise ValueError('bounded status required')
    status=strict_json(raw)
    if not isinstance(status,dict) or type(status.get('running')) is not bool or not isinstance(status.get('status'),str):raise ValueError('known running/status required')
    if not status['running'] or status['status']!='running':issues.append(service+' is not running')
    if 'health' in status:
     if not isinstance(status['health'],str) or status['health'] not in {'healthy','unhealthy','starting','none',''}:raise ValueError('known health state required')
     if status['health'] not in {'healthy','none',''}:issues.append(service+' health is not healthy')
   except Exception:
    self.stopped=True;return self.Result(None,['Scoped status observation unavailable or malformed'])
  return self.Result(not issues,issues)
 def validate(self,deadline,sustained_seconds=0,poll_seconds=1):
  import math
  if any(type(x) not in (int,float) or not math.isfinite(x) for x in [deadline,sustained_seconds,poll_seconds]) or not 0<=sustained_seconds<=30 or not 0<poll_seconds<=60:raise ValueError('explicit finite observation window required')
  silence=None
  while self.clock()<deadline:
   result=self.sample();now=self.clock()
   if now>=deadline:self.stopped=True;return self.Result(None,['Weak status observation deadline exhausted'])
   if result.success is None:return result
   if result.success is False:return result
   if silence is None:silence=now
   if now-silence>=sustained_seconds:return result
   self.sleep(min(poll_seconds,max(0.,deadline-now)))
  self.stopped=True;return self.Result(None,['Weak status observation deadline exhausted'])
