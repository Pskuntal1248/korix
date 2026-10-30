import json,unittest
from korix_adapter.graph_rollback import GraphRollback
class GraphTests(unittest.TestCase):
 def test_mixed_key_order_and_drift_stop(self):
  class C:
   def __init__(self):self.v={('env','app','MODE'):'broken',('config','app','MODE'):'bad'}
   def call(self,n,a):
    k=(n.split('_')[-1],a['service'],a['key'])
    if n.startswith('get_'):return {'ok':True,'output':json.dumps({'value':self.v[k]})}
    self.v[k]=a['value'];return {'ok':True,'output':'changed'}
  c=C();cat=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_service_env','set_service_env','get_service_config','set_service_config','submit']];j=GraphRollback(c,cat)
  j.call('set_service_env',{'service':'app','key':'MODE','value':'ok'});j.call('set_service_config',{'service':'app','key':'MODE','value':'good'});j.call('rollback',{});self.assertEqual(c.v[('config','app','MODE')],'bad');self.assertEqual(c.v[('env','app','MODE')],'ok')
  c.v[('env','app','MODE')]='drift'
  with self.assertRaises(RuntimeError):j.call('rollback',{})
  self.assertTrue(j.stopped);self.assertEqual(c.v[('env','app','MODE')],'drift')
 def test_actual_driver_graph_key_retry_and_telemetry(self):
  import os,pathlib,subprocess
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('exact graph source/dependencies required')
  code=r'''
import asyncio,json,sys
from korix_adapter.stratus_driver import run
mixed=len(sys.argv)>2;calls=[];value='broken';source_value='old';inference=0
class C:
 def call(self,n,a):
  global value,source_value,inference
  calls.append((n,dict(a)))
  if n=='llm':
   if 'prompt' in a:return {'ok':True,'output':'complete local authored summary'}
   inference+=1;sequence=['get_metrics','submit_diagnosis','set_service_env','submit','set_service_env','submit'] if not mixed else ['submit_diagnosis','write_source','set_service_env','rebuild_app','submit','write_source','set_service_env','rebuild_app','submit'];name=sequence[inference-1];params={'query':'up'} if name=='get_metrics' else {'component':'app','cause':'config'} if name=='submit_diagnosis' else {'service':'app','key':'MODE','value':'wrong' if inference==3 else 'ok'} if name=='set_service_env' else {}
   if name=='write_source':params={'path':'app.py','content':'wrong' if inference==2 else 'good'}
   return {'ok':True,'output':json.dumps({'role':'assistant','content':'','tool_calls':[{'id':str(inference),'type':'function','function':{'name':name,'arguments':json.dumps(params)}}]})}
  if n=='read_source':return {'ok':True,'output':source_value}
  if n=='write_source':source_value=a['content']
  if n=='get_metrics':return {'ok':True,'output':'{"status":"success","data":{}}'}
  if n=='service_status':return {'ok':True,'output':'{"running":true,"status":"running"}'}
  if n=='service_http_get':return {'ok':True,'output':json.dumps({'status':200 if value=='ok' else 503,'body':'app','truncated':False})}
  if n=='get_service_env':return {'ok':True,'output':json.dumps({'value':value})}
  if n=='set_service_env':value=a['value']
  return {'ok':True,'output':'accepted'}
names=['get_metrics','service_status','service_http_get','get_service_env','set_service_env','submit_diagnosis','submit'];names+=['read_source','write_source','rebuild_app'] if mixed else [];tools=[{'name':n,'description':n,'inputSchema':{}} for n in names]
r=asyncio.run(run(C(),'app broken',tools,sys.argv[1],{'path':'/','status':200},graph_service='app',max_attempts=2,source_editable_paths=['app.py'] if mixed else None,controller_output_bound=65536 if mixed else None))
assert r['submitted'] and r['rollback_scope']==('mixed declared graph keys and source candidates' if mixed else 'declared graph env/config keys')
assert [a['value'] for n,a in calls if n=='set_service_env']==['wrong','broken','ok'],calls
assert sum(n=='submit' for n,a in calls)==1 and calls[-1][0]=='submit'
'''
  for suffix in [[],['mixed']]:
   r=subprocess.run([python,'-c',code,source]+suffix,capture_output=True,text=True,timeout=15,cwd=pathlib.Path(__file__).parent);self.assertEqual(r.returncode,0,r.stdout+r.stderr)
