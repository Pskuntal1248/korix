"""Scoped Docker weak-oracle MCP companion, not hidden grading or full Stratus.

Fixed operator-owned threshold config and bounded per-check timeout. Client may
request observations only; cannot select tools/services/thresholds or submit.
"""
import argparse,json,sys,time,math,threading
from .control import controller,load_bounded
from .stratus_oracle import StatusOracle
from .stratus_metrics import MetricsOracle
from .native import catalog_names
from .mcp import MCPServer

def catalog(http=False):
 tools=[{'name':'weak_status','description':'Current scoped Docker running/status observation, not workload success. Unknown remains unknown.','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}, {'name':'weak_metrics','description':'Current scoped numeric sample against operator-fixed ceilings, not independent repair truth. Unknown remains unknown.','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]
 if http:tools.append({'name':'weak_http','description':'Fixed public HTTP contract observation, not hidden grading or workload generation.','inputSchema':{'type':'object','properties':{},'additionalProperties':False}})
 return tools

class Endpoint:
 def __init__(self,source,channel,tools,thresholds,seconds=5,service=None,http_contract=None):
  names=catalog_names(tools)
  if type(seconds) not in (int,float) or not math.isfinite(seconds) or not 0<seconds<=30:raise ValueError('finite bounded observation timeout required')
  status='service_status' if service else 'app_status';metrics='service_metrics' if service else 'app_metrics'
  if not {status,metrics}<=names:raise ValueError('both scoped status and metric tools required')
  self.status=StatusOracle(source,channel,status,[service] if service else None);self.metrics=MetricsOracle(source,channel,thresholds,service);self.seconds=seconds;self.lock=threading.Lock();self.stopped=False
  from .stratus_http import HTTPOracle
  if http_contract is not None and ('service_http_get' if service is not None else 'http_get') not in names:raise ValueError('fixed scoped HTTP tool required')
  self.http=HTTPOracle(source,channel,http_contract,service) if http_contract is not None else None
 def call(self,name,args):
  with self.lock:
   if self.stopped:return {'ok':False,'error':'Weak oracle endpoint stopped; do not retry.'}
   if args or name not in ({'weak_status','weak_metrics','weak_http'} if self.http else {'weak_status','weak_metrics'}):return {'ok':False,'error':'Only fixed no-argument observations allowed.'}
   oracle=self.status if name=='weak_status' else self.http if name=='weak_http' else self.metrics
   result=oracle.validate(time.monotonic()+self.seconds)
   if result.success is None:self.stopped=True
   return {'ok':True,'output':json.dumps({'success':result.success,'kind':'weak Docker observation only','independent_repair_verdict':None,'issues':result.issues if hasattr(result,'issues') else str(result)},separators=(',',':'))}

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['source','socket','catalog','thresholds']:p.add_argument('--'+key,required=True)
 p.add_argument('--http-contract');p.add_argument('--seconds',type=float,default=5);p.add_argument('--service');a=p.parse_args()
 with controller(a.socket) as channel:MCPServer(Endpoint(a.source,channel,load_bounded(a.catalog),load_bounded(a.thresholds),a.seconds,a.service,load_bounded(a.http_contract) if a.http_contract else None),catalog(bool(a.http_contract))).serve(sys.stdin,sys.stdout)
if __name__=='__main__':
 try:main()
 except (ValueError,RuntimeError,OSError):raise SystemExit('Weak oracle companion stopped: invalid or unavailable scoped controller.')
