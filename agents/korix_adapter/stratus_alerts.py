"""Exact pinned AlertOracle polling, with Docker-native controller alert reads.

No kubectl/subprocess/network destination. Public namespace label is explicit
configuration, never hidden fault metadata. Unknown result stops in the driver.
"""
import ast,hashlib,logging,re,time
from pathlib import Path
from .stratus_oracle import result_type
from .chat_bridge import strict_json
SOURCE='clients/stratus/weak_oracles/alert_oracle.py'
SHA='bffef3d5d23eab7b96c8bbd5133da2ebedbc12102d7c47ee5fbf0a381930c69b'
def build(source,channel,namespace,deadline,clock=time.monotonic,sleep=time.sleep):
 path=Path(source).absolute()/SOURCE
 if any(p.is_symlink() for p in [path,*path.parents]) or not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest()!=SHA:raise ValueError('exact alert source required')
 if not isinstance(namespace,str) or not re.fullmatch('[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}',namespace):raise ValueError('explicit public alert namespace required')
 nodes=[n for n in ast.parse(path.read_text()).body if isinstance(n,ast.ClassDef) and n.name=='AlertOracle']
 if len(nodes)!=1:raise ValueError('exact alert class required')
 scope={'BaseOracle':object,'OracleResult':result_type(source),'time':type('Clock',(),{'monotonic':staticmethod(clock),'sleep':staticmethod(sleep)}),'logger':logging.getLogger('korix.pinned-alerts'),'_SUSTAINED_SILENCE_SECONDS':120,'_POLL_INTERVAL_SECONDS':10,'_BUFFER_SECONDS':30,'_RESOLVE_GRACE_SECONDS':300,'_get_benchmark_status':lambda:'mitigation'}
 exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-AlertOracle','exec'),scope)
 class Scoped(scope['AlertOracle']):
  def _query_firing_alerts(self):
   response=channel.call('get_alerts',{})
   if not isinstance(response,dict) or response.get('ok') is not True:return None
   raw=response.get('output')
   if not isinstance(raw,str) or len(raw.encode())>16384:return None
   try:
    payload=strict_json(raw);alerts=payload['data']['alerts']
    if payload.get('status')!='success' or not isinstance(alerts,list):return None
    firing=[]
    for alert in alerts:
     if not isinstance(alert,dict) or not isinstance(alert.get('labels'),dict) or alert.get('state') not in {'pending','firing','inactive'}:return None
     if alert['state']=='firing' and alert['labels'].get('namespace')==self.namespace:firing.append(alert)
    return firing
   except (ValueError,KeyError,TypeError):return None
  def sample(self):
   firing=self._query_firing_alerts()
   return self.Result(None,['alert read unknown']) if firing is None else self.Result(not firing,['firing public alerts'] if firing else [])
  Result=scope['OracleResult']
 return Scoped(namespace,deadline=deadline)
