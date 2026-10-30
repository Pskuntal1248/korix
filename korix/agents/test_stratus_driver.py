import os,pathlib,subprocess,unittest
class ActualDriverTests(unittest.TestCase):
 def test_actual_graph_validate_rollback_reflection_and_unknown_stop(self):
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('exact pinned graph dependencies/source required')
  code=r'''
import asyncio,json,sys
from korix_adapter.stratus_driver import run
source,mode=sys.argv[1:];capability=mode.startswith('preflight-');mode=mode.removeprefix('preflight-');source_mode=mode.startswith('source-');mode=mode.removeprefix('source-');capture={};metrics=mode.startswith('metrics-');mode=mode.removeprefix('metrics-');full_client=mode.endswith('-roles');mode=mode.removesuffix('-roles');calls=[];value='broken';native=0;summary=0;sets=0;observes=0;clock_value=[0.]
class C:
 def call(self,name,args):
  global value,native,summary,sets,observes
  calls.append((name,dict(args)))
  if name=='llm':
   if 'preflight' in args:
    if mode=='probe-refused':return {'ok':False}
    return {'ok':True,'output':json.dumps({'role':'assistant','content':'ok','tool_calls':[{'type':'function','id':'echo-one','function':{'name':'preflight_echo','arguments':'{"value":"ok"}'}}] if args['preflight']=='tool' else []})}
   if 'prompt' in args:
    summary+=1
    return {'ok':False} if mode=='summary-unknown' else {'ok':True,'output':'Complete authored diagnosis/reflection, not grader truth'}
   native+=1
   messages=json.loads(args['messages'])
   if full_client and mode!='mitigation' and native==1:
    assert messages[0]=={'role':'system','content':'Diagnose only with declared read-only Docker tools. No Kubernetes, mutation or hidden evaluator.'},messages
    assert messages[1]['role']=='user' and 'App broken' in messages[1]['content']
   elif full_client and (mode=='mitigation' or native>1):
    assert messages[0]=={'role':'system','content':'Mitigate only the declared Docker tools. No Kubernetes, shell or hidden evaluator.'},messages
    assert messages[1]['role']=='user' and 'App broken' in messages[1]['content']
    if len(messages)>2:assert messages[-2]['role']=='assistant' and messages[-1]['role']=='tool'
   elif not full_client:assert messages[0]['role']=='user'
   names=['set_env','submit'] if mode=='mitigation' else ['submit_diagnosis','set_env','submit','set_env','submit']
   if source_mode:names=['submit_diagnosis','set_env','rebuild_app','submit','set_env','rebuild_app','submit'] if mode!='no-rebuild' else ['submit_diagnosis','set_env','submit']
   name=names[native-1];name='write_source' if source_mode and name=='set_env' else name;params={'component':'app','cause':'candidate'} if name=='submit_diagnosis' else {'key':'APP_MODE','value':'wrong' if native==2 and mode!='mitigation' else 'ok'} if name=='set_env' else {}
   if source_mode and name=='write_source':params={'path':'server.py','content':'wrong' if native==2 else 'ok'}
   return {'ok':True,'output':json.dumps({'role':'assistant','content':'','tool_calls':[{'id':str(native),'type':'function','function':{'name':name,'arguments':json.dumps(params)}}]})}
  if name=='app_metrics':return {'ok':True,'output':json.dumps({'cpu_percent':5})}
  if name=='app_status' and mode=='status-unknown':return {'ok':True,'output':'{}'}
  if name=='app_status':return {'ok':True,'output':json.dumps({'running':True,'status':'running'})}
  if name=='http_get':
   observes+=1
   if mode=='deadline':clock_value[0]=2001
   if mode=='unknown' and observes==2:return {'ok':True,'output':'{}'}
   return {'ok':True,'output':json.dumps({'status':200 if value=='ok' else 503,'body':'app','truncated':False})}
  if name=='read_source':return {'ok':True,'output':value}
  if name=='write_source':
   sets+=1
   if mode=='rollback-unknown' and sets==2:return {'ok':False}
   value=args['content'];return {'ok':True,'output':'source accepted'}
  if name=='get_env':return {'ok':True,'output':'APP_MODE='+value+'\n'}
  if name=='set_env':
   sets+=1
   if mode=='rollback-unknown' and sets==2:return {'ok':False}
   value=args['value'];return {'ok':True,'output':'changed'}
  return {'ok':True,'output':'accepted, not grader truth'}
tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','app_status','http_get','submit_diagnosis','submit']]
if source_mode:
 tools=[t for t in tools if t['name'] not in {'get_env','set_env'}]+[{'name':n,'description':n,'inputSchema':{}} for n in ['read_source','write_source','rebuild_app']]
if metrics:tools.append({'name':'app_metrics','description':'fixed numeric sample','inputSchema':{}})
if mode=='badcatalog':tools.append({'name':'restart_app','description':'restart','inputSchema':{}})
try:r=asyncio.run(run(C(),'App broken',tools,source,{'path':'/','status':200},capability_preflight=capability,private_capture=capture,source_editable_paths=['server.py'] if source_mode else None,controller_output_bound=65536 if source_mode else None,metrics_thresholds={'cpu_percent':10} if metrics else None,full_client=full_client,max_attempts=1 if mode in ['exhausted','none'] else 2,retry_mode=mode if mode in ['none','naive'] else None,clock=lambda:clock_value[0],stage_observer=iter(['diagnosis','error']).__next__ if mode=='stage-unknown' else iter(['diagnosis','done']).__next__ if mode=='diagnosis-done' else None,start_stage=mode if mode in ['mitigation','done'] else 'diagnosis'))
except (ValueError,RuntimeError):
 assert mode in ['unknown','rollback-unknown','summary-unknown','badcatalog','deadline','status-unknown','stage-unknown','no-rebuild','probe-refused'],(mode,calls)
 assert not any(n=='submit' for n,a in calls)
 if mode=='unknown':assert sets==1 and value=='wrong'
 if mode=='rollback-unknown':assert sets==2
 if mode in ['summary-unknown','stage-unknown']:assert sets==0 and native==1
 if mode=='probe-refused':assert native==0 and sets==0 and sum('preflight' in a for n,a in calls)==1
 if mode=='badcatalog':assert calls==[]
 if mode=='status-unknown':assert calls==[('app_status',{})] and observes==0
else:
 if mode=='diagnosis-done':
  assert native==1 and summary==1 and not r['submitted'] and r['diagnosis_submitted'] and r['controller_stage']=='done';assert not any(n in ['set_env','submit'] for n,a in calls);raise SystemExit(0)
 if mode=='done':
  assert calls==[] and not r['submitted'];raise SystemExit(0)
 if mode=='mitigation':
  assert len(r['stages'])==1 and summary==0 and native==2 and value=='ok' and calls[-1][0]=='submit';raise SystemExit(0)
 if mode=='none':
  import tempfile,pathlib
  from korix_adapter.stratus_trajectory import save
  with tempfile.TemporaryDirectory() as directory:
   exported=save(source,capture['trajectories'],pathlib.Path(directory)/'none-private','none-driver',r['diagnosis_statistics'],r['client_statistics'])
   assert pathlib.Path(exported['private_statistics_csv']).is_file()
  assert len(r['stages'])==2 and sets==1 and summary==1 and calls[-1][0]=='submit' and r['retry_mode']=='none';raise SystemExit(0)
 if mode=='naive':
  assert len(r['weak_observation_results'])==2 and sets==2 and summary==1 and value=='ok' and [a['value'] for n,a in calls if n=='set_env']==['wrong','ok'];raise SystemExit(0)
 if mode=='exhausted':
  assert len(r['weak_observation_results'])==1 and r['weak_observation_results'][0] is False and value=='wrong' and sets==1 and summary==1 and calls[-1][0]=='submit'
  raise SystemExit(0)
 assert mode=='pass',mode
 if metrics:assert r['numeric_metrics_observation'] and sum(n=='app_metrics' for n,a in calls)==3
 assert capture['trajectories'][0]['stage']=='diagnosis' and capture['trajectories'][0]['events']
 assert any(e.get('messages') for t in capture['trajectories'] for e in t['events'])
 import tempfile,pathlib
 from korix_adapter.stratus_trajectory import save
 with tempfile.TemporaryDirectory() as directory:
  exported=save(source,capture['trajectories'],pathlib.Path(directory)/'private','actual-driver',r['diagnosis_statistics'],r['client_statistics'])
  assert exported['stage_count']==len(capture['trajectories']) and exported['event_count']>0
  assert pathlib.Path(exported['private_statistics_csv']).is_file() and exported['statistics_billing_authority'] is False
  assert exported['contains_private_messages'] and not exported['public_share_allowed']

 assert len(r['weak_observation_results'])==2 and summary==2 and value=='ok' and r['repair_passed'] is None
 if source_mode:
  assert [a['content'] for n,a in calls if n=='write_source']==['wrong','broken','ok']
  assert r['rollback_scope']=='explicit small source candidates' and sum(n=='rebuild_app' for n,a in calls)==3
 else:assert [a['value'] for n,a in calls if n=='set_env']==['wrong','broken','ok']
 assert sum(n=='submit' for n,a in calls)==1 and calls[-1][0]=='submit'
'''
  for mode in ['pass','unknown','rollback-unknown','summary-unknown','badcatalog','deadline','status-unknown','exhausted','none','naive','mitigation','done','pass-roles','naive-roles','mitigation-roles','metrics-pass','source-pass','source-unknown','source-rollback-unknown','diagnosis-done','stage-unknown','source-no-rebuild','preflight-pass','preflight-probe-refused']:
   p=subprocess.run([python,'-c',code,source,mode],capture_output=True,text=True,timeout=15,cwd=pathlib.Path(__file__).parent)
   self.assertEqual(p.returncode,0,p.stdout+p.stderr)

class DriverSourceTests(unittest.TestCase):
 def test_tampered_driver_refuses_before_controller_contact(self):
  source=os.environ.get('KORIX_STRATUS_SOURCE');python=os.environ.get('KORIX_STRATUS_PYTHON')
  if not source or not python:self.skipTest('exact pinned dependency environment required')
  code=r'''
import asyncio,sys,tempfile,pathlib,shutil
from korix_adapter.stratus_driver import run,DRIVER
source=sys.argv[1]
class C:
 def call(self,*args):raise AssertionError('tampered source touched controller')
tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','app_status','http_get','submit_diagnosis','submit']]
with tempfile.TemporaryDirectory() as d:
 root=pathlib.Path(d)
 # Only the driver is needed to establish fail-before-effects ordering.
 target=root/DRIVER;target.parent.mkdir(parents=True);target.write_text('tampered')
 try:asyncio.run(run(C(),'app broken',tools,root,{'path':'/','status':200}))
 except ValueError:pass
 else:raise AssertionError('accepted tampered driver')
'''
  result=subprocess.run([python,'-c',code,source],capture_output=True,text=True,timeout=10,cwd=pathlib.Path(__file__).parent)
  self.assertEqual(result.returncode,0,result.stdout+result.stderr)
