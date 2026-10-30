import json,tempfile,unittest
from pathlib import Path
from korix_adapter.jev_controller import Evaluator,JevController
SOURCE=Path(__file__).parent/'upstream_sregym'
class Channel:
 def __init__(self):self.calls=[];self.support=.9;self.refuse=False
 def call(self,name,args):
  self.calls.append((name,args))
  if name=='llm':
   if self.refuse:return {'ok':False,'error':'unknown billing STOP'}
   request=json.loads(args['prompt']);answers={}
   for key,q in request['questions'].items():
    if q['type']=='noul':answers[key]={'type':'noul','noul':self.support}
    elif q['type']=='choice':answers[key]={'type':'choice','choice':'test_1','confidence':.8,'probabilities':{name:1. if name=='test_1' else 0. for name in q['criteria']}}
    else:answers[key]={'type':'score','score':3,'confidence':.8}
   return {'ok':True,'output':json.dumps({'answers':answers})}
  return {'ok':True,'output':'scoped app unhealthy' if name=='app_status' else 'accepted'}
CATALOG=[{'name':name,'description':name,'inputSchema':{'type':'object'}} for name in ['app_status','submit','submit_diagnosis']]
class JevControllerTests(unittest.TestCase):
 def candidates(self):return [{'hypothesis':'cause '+str(i),'command':'status api','supports_if':'unhealthy','rejects_if':'healthy'} for i in range(3)]
 def test_actual_pinned_plan_review_submit_shared_channel_unknown_usage(self):
  c=Channel();j=JevController(SOURCE,c,'opaque-run-1',CATALOG)
  r=j.call('jev_plan',{'observations':{'status':'unhealthy'},'tests':self.candidates()});self.assertEqual(r['usage'],{'input_tokens':None,'output_tokens':None});self.assertEqual(r['guidance']['tests'][0]['id'],'test_1')
  r=j.call('jev_review_submit',{'stage':'mitigation','observations':{},'diagnosis':'bad config','applied_action':'set config'});self.assertEqual(r['status'],'accepted');self.assertIsNone(r['repair_passed']);self.assertEqual(c.calls[-1],('submit',{}));before=len(c.calls)
  with self.assertRaises(RuntimeError):j.call('jev_review_submit',{'stage':'mitigation','observations':{},'diagnosis':'bad config','applied_action':'set config'})
  self.assertEqual(len(c.calls),before)
 def test_refusal_no_submit_no_blind_retry(self):
  c=Channel();c.refuse=True;j=JevController(SOURCE,c,'opaque-run-1',CATALOG)
  with self.assertRaises(RuntimeError):j.call('jev_plan',{'observations':{},'tests':self.candidates()})
  self.assertEqual([n for n,a in c.calls],['app_status','llm'])
  with self.assertRaises(RuntimeError):j.call('jev_plan',{'observations':{},'tests':self.candidates()})
  self.assertEqual([n for n,a in c.calls],['app_status','llm'])
 def test_replan_required_and_no_arbitrary_tool_dispatch(self):
  c=Channel();c.support=.2;j=JevController(SOURCE,c,'opaque-run-1',CATALOG)
  r=j.call('jev_review_submit',{'stage':'mitigation','observations':{},'diagnosis':'cause','applied_action':'fix'});self.assertEqual(r['next_tool'],'jev_plan');self.assertFalse(any(n=='submit' for n,a in c.calls))
  with self.assertRaises(ValueError):j.call('shell',{})
 def test_invalid_diagnosis_labels_refuse_before_snapshot_or_inference(self):
  c=Channel();j=JevController(SOURCE,c,'opaque-run-1',CATALOG)
  with self.assertRaises(ValueError):j.call('jev_review_submit',{'stage':'diagnosis','observations':{},'diagnosis':'cause'})
  self.assertFalse(c.calls)
 def test_call_limit_counts_refusals(self):
  c=Channel();e=Evaluator(c);e.calls=40
  with self.assertRaises(RuntimeError):e({},{} )
  self.assertFalse(c.calls)

class JevMCPTests(unittest.TestCase):
 def init(self,s):
  s.handle({'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}});s.handle({'jsonrpc':'2.0','method':'notifications/initialized'})
 def test_real_mcp_plan_scoped_review_and_fail_closed_endpoint(self):
  from korix_adapter.jev_mcp import Endpoint,catalog
  from korix_adapter.mcp import MCPServer
  c=Channel();j=JevController(SOURCE,c,'opaque-run-1',CATALOG);s=MCPServer(Endpoint(j),catalog());self.init(s)
  r=s.handle({'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':'jev_plan','arguments':{'observations':{},'tests':JevControllerTests().candidates()}}});self.assertFalse(r['result']['isError']);result=json.loads(r['result']['content'][0]['text']);self.assertIsNone(result['usage']['input_tokens'])
  c.refuse=True
  request={'jsonrpc':'2.0','id':3,'method':'tools/call','params':{'name':'jev_plan','arguments':{'observations':{},'tests':JevControllerTests().candidates()}}}
  self.assertTrue(s.handle(request)['result']['isError']);before=len(c.calls);self.assertTrue(s.handle(request)['result']['isError']);self.assertEqual(len(c.calls),before)


class JevPackageTests(unittest.TestCase):
 def test_exact_companion_package_atomic_hashes_no_executable_or_network(self):
  import hashlib
  from korix_adapter.jev_package import prepare
  with tempfile.TemporaryDirectory() as tmp:
   target=Path(tmp)/'companion';prepare(SOURCE,target)
   with self.assertRaises(ValueError):prepare(SOURCE,target)
   manifest=json.loads((target/'manifest.json').read_text());self.assertFalse(manifest['verified_container']);self.assertIn('NOT TypeSafe',manifest['provider'])
   for name,digest in manifest['files'].items():self.assertEqual(hashlib.sha256((target/name).read_bytes()).hexdigest(),digest)
   self.assertFalse((target/'Dockerfile').exists());self.assertTrue((target/'upstream/LICENSE.txt').exists())

if __name__=='__main__':unittest.main()

class GraphJevTests(unittest.TestCase):
 def test_fixed_graph_snapshot_never_falls_back_to_primary_app(self):
  from pathlib import Path
  import json
  from korix_adapter.jev_controller import JevController
  source=Path(__file__).parent/'upstream_sregym'
  tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['service_status','submit']]
  calls=[]
  class C:
   def call(self,n,a):calls.append((n,a));return {'ok':True,'output':'{"running":false,"status":"exited"}'}
  j=JevController(source,C(),'opaque-run-1',tools,service='db')
  snapshot=j.jev.snapshot('opaque-run-1');self.assertIn('declared service',snapshot['kind']);self.assertEqual(calls,[('service_status',{'service':'db'})])
  with self.assertRaises(ValueError):JevController(source,C(),'opaque-run-1',tools,service='../db')
  with self.assertRaises(ValueError):JevController(source,C(),'opaque-run-1',tools)
  self.assertEqual(len(calls),1)

class EvaluatorUnknownTests(unittest.TestCase):
 def test_malformed_or_unexpected_model_receipt_never_retries(self):
  from korix_adapter.jev_controller import Evaluator
  for response in [[],None,{'ok':False},{'ok':True,'output':'bad'},{'ok':True,'output':'{}'}]:
   class Broken:
    def __init__(self):self.calls=0
    def call(self,*args):self.calls+=1;return response
   c=Broken();e=Evaluator(c)
   for _ in range(2):
    with self.assertRaises(RuntimeError):e({}, {})
   self.assertEqual(c.calls,1)
