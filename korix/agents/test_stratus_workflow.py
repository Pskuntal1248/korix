import asyncio,json,unittest
from pathlib import Path
from unittest.mock import patch
from korix_adapter.stratus_workflow import run
SOURCE=Path(__file__).parent/'upstream_sregym'
TOOLS=[{'name':n,'description':n,'inputSchema':{}} for n in ['app_status','app_metrics','submit_diagnosis','submit']]
class C:
 def __init__(self,statuses):self.statuses=list(statuses);self.calls=[]
 def call(self,name,args):
  self.calls.append(name)
  if name=='app_status':return {'ok':True,'output':json.dumps(self.statuses.pop(0))}
  if name=='app_metrics':return {'ok':True,'output':'{"cpu_percent":2}'}
  return {'ok':True,'output':'accepted'}
class WorkflowTests(unittest.TestCase):
 def test_known_unhealthy_preflight_stages_then_weak_failed_postflight_not_grade(self):
  c=C([{'running':False,'status':'exited'},{'running':False,'status':'exited'}])
  async def stages(channel,task,catalog,source,*args):
   self.assertEqual(task,'full original symptom');channel.call('submit_diagnosis',{});channel.call('submit',{});return {'stages':[{'stage':'diagnosis'},{'stage':'repair'}]}
  with patch('korix_adapter.stratus.run_stages',stages):r=asyncio.run(run(c,'full original symptom',TOOLS,SOURCE,thresholds={'cpu_percent':10}))
  self.assertFalse(r['weak_preflight']['success']);self.assertFalse(r['weak_postflight']['success']);self.assertIsNone(r['repair_passed']);self.assertFalse(r['automatic_retry_or_rollback'])
  self.assertEqual(c.calls,['app_status','app_metrics','submit_diagnosis','app_status','app_metrics','submit'])
 def test_unknown_preflight_no_inference_or_effects(self):
  c=C([{}])
  with self.assertRaises(RuntimeError):asyncio.run(run(c,'symptom',TOOLS,SOURCE))
  self.assertEqual(c.calls,['app_status'])
 def test_unknown_postflight_not_a_success_and_no_retry(self):
  c=C([{'running':True,'status':'running'},{}])
  async def stages(channel,*args):channel.call('submit',{});return {'stages':[]}
  with patch('korix_adapter.stratus.run_stages',stages):
   with self.assertRaises(RuntimeError):asyncio.run(run(c,'symptom',TOOLS,SOURCE))
  self.assertEqual(c.calls,['app_status','app_status'])
 def test_invalid_config_before_effects(self):
  for params in [{'max_seconds':float('nan')},{'sustained_seconds':31},{'thresholds':{'hidden_grade':1}}]:
   c=C([])
   with self.assertRaises(ValueError):asyncio.run(run(c,'symptom',TOOLS,SOURCE,**params))
   self.assertEqual(c.calls,[])

class ActualWorkflowTests(unittest.TestCase):
 def test_optional_actual_pinned_graph_both_stages_and_observations(self):
  import os,subprocess
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('exact graph dependencies/source required')
  script=r'''
import asyncio,json,sys
from korix_adapter.stratus_workflow import run
names=['app_status','app_metrics','submit_diagnosis','submit'];tools=[{'name':n,'description':n,'inputSchema':{}} for n in names]
class C:
 def __init__(self):self.calls=[];self.models=0;self.statuses=0
 def call(self,n,a):
  self.calls.append(n)
  if n=='app_status':self.statuses+=1;out=json.dumps({'running':self.statuses>1,'status':'running' if self.statuses>1 else 'exited'})
  elif n=='app_metrics':out='{"cpu_percent":2}'
  elif n=='llm':
   self.models+=1;name='submit_diagnosis' if self.models==1 else 'submit';out=json.dumps({'role':'assistant','content':'','tool_calls':[{'id':str(self.models),'type':'function','function':{'name':name,'arguments':'{}'}}]})
  else:out='accepted'
  return {'ok':True,'output':out}
c=C();r=asyncio.run(run(c,'Original complete symptom',tools,sys.argv[1],thresholds={'cpu_percent':100}))
assert c.calls==['app_status','app_metrics','llm','submit_diagnosis','llm','app_status','app_metrics','submit'],c.calls
assert r['submitted'] and r['repair_passed'] is None and r['weak_postflight']['success'] is True
assert r['weak_preflight']['success'] is False
assert len(r['scoped_action_telemetry']['events'])==8
print('actual scoped workflow passed')
'''
  result=subprocess.run([python,'-c',script,source],cwd=Path(__file__).parent,capture_output=True,text=True,timeout=15)
  self.assertEqual(result.returncode,0,result.stdout+result.stderr)

class CompletionBoundaryTests(unittest.TestCase):
 def test_no_observation_after_controller_terminal_submit(self):
  class Closed(C):
   def __init__(self):super().__init__([{'running':False,'status':'exited'},{'running':True,'status':'running'}]);self.closed=False
   def call(self,name,args):
    if self.closed:raise AssertionError('controller channel used after final submit')
    r=super().call(name,args)
    if name=='submit':self.closed=True
    return r
  c=Closed()
  async def stages(channel,*args):channel.call('submit_diagnosis',{});channel.call('submit',{});return {'stages':[]}
  with patch('korix_adapter.stratus.run_stages',stages):r=asyncio.run(run(c,'symptom',TOOLS,SOURCE))
  self.assertTrue(c.closed);self.assertTrue(r['weak_postflight']['success']);self.assertEqual(c.calls[-1],'submit')

class GraphScopeTests(unittest.TestCase):
 def test_fixed_dependency_status_and_metrics_share_channel_before_terminal(self):
  tools=[dict(t,name={'app_status':'service_status','app_metrics':'service_metrics'}.get(t['name'],t['name'])) for t in TOOLS]
  class Graph:
   def __init__(self):self.calls=[]
   def call(self,n,a):
    self.calls.append((n,a))
    if n in {'service_status','service_metrics'}:
     self_outer.assertEqual(a,{'service':'db'})
     out='{"running":true,"status":"running"}' if n=='service_status' else '{"cpu_percent":5}'
    else:out='accepted'
    return {'ok':True,'output':out}
  self_outer=self;c=Graph()
  async def stages(channel,*args):channel.call('submit_diagnosis',{});channel.call('submit',{});return {'stages':[]}
  with patch('korix_adapter.stratus.run_stages',stages):r=asyncio.run(run(c,'Investigate declared db',tools,SOURCE,thresholds={'cpu_percent':10},service='db'))
  self.assertEqual(r['observation_scope'],'declared-service');self.assertTrue(r['weak_postflight']['success']);self.assertEqual(c.calls[-1][0],'submit')
  self.assertFalse(any(n in {'app_status','app_metrics'} for n,a in c.calls))
 def test_service_not_model_selected_or_unbounded_and_wrong_catalog_refused_before_effects(self):
  for service in ['../db','db,api','',{},'db']:
   c=C([])
   with self.assertRaises(ValueError):asyncio.run(run(c,'symptom',TOOLS,SOURCE,service=service))
   self.assertEqual(c.calls,[])

class FunctionalHTTPWorkflowTests(unittest.TestCase):
 def test_weak_http_known_failure_preflight_and_recovery_before_submit(self):
  class HTTP(C):
   def __init__(self):super().__init__([{'running':True,'status':'running'},{'running':True,'status':'running'}]);self.samples=0
   def call(self,n,a):
    if n=='http_get':
     self.calls.append(n);self.samples+=1
     return {'ok':True,'output':json.dumps({'status':503 if self.samples==1 else 200,'body':'public','truncated':False})}
    return super().call(n,a)
  c=HTTP();tools=TOOLS+[{'name':'http_get','description':'get','inputSchema':{}}]
  async def stages(channel,*args):channel.call('submit_diagnosis',{});channel.call('submit',{});return {'stages':[]}
  with patch('korix_adapter.stratus.run_stages',stages):r=asyncio.run(run(c,'Public serving operation should work',tools,SOURCE,http_contract={'path':'/','status':200}))
  self.assertFalse(r['weak_http_preflight']['success']);self.assertTrue(r['weak_http_postflight']['success']);self.assertIsNone(r['repair_passed']);self.assertEqual(c.calls,['app_status','http_get','submit_diagnosis','app_status','http_get','submit'])
 def test_unknown_http_preflight_stops_before_inference(self):
  c=C([{'running':True,'status':'running'}]);tools=TOOLS+[{'name':'http_get','description':'get','inputSchema':{}}]
  with self.assertRaises(RuntimeError):asyncio.run(run(c,'symptom',tools,SOURCE,http_contract={'path':'/','status':200}))
  self.assertEqual(c.calls,['app_status','http_get'])

class UnknownPostflightStopTests(unittest.TestCase):
 def test_numeric_or_http_unknown_never_forwards_terminal_submit(self):
  tools=TOOLS+[{'name':'http_get','description':'get','inputSchema':{}}]
  for unknown in ['app_metrics','http_get']:
   class Channel:
    def __init__(self):self.calls=[];self.counts={}
    def call(self,n,a):
     self.calls.append(n);self.counts[n]=self.counts.get(n,0)+1
     if n==unknown and self.counts[n]>1:out='{}'
     elif n=='app_status':out='{"running":true,"status":"running"}'
     elif n=='app_metrics':out='{"cpu_percent":2}'
     elif n=='http_get':out='{"status":200,"body":"ok","truncated":false}'
     else:out='accepted'
     return {'ok':True,'output':out}
   c=Channel()
   async def stages(channel,*args):channel.call('submit',{});return {'stages':[]}
   with patch('korix_adapter.stratus.run_stages',stages):
    with self.assertRaises(RuntimeError):asyncio.run(run(c,'symptom',tools,SOURCE,thresholds={'cpu_percent':10},http_contract={'path':'/','status':200}))
   self.assertNotIn('submit',c.calls);self.assertEqual(c.calls[-1],unknown)
