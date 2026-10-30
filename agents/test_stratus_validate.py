import os,pathlib,subprocess,unittest
class ValidateTests(unittest.TestCase):
 def test_actual_graph_validate_rollback_reflection_and_unknown_stop(self):
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('exact pinned graph dependencies/source required')
  code=r'''
import asyncio,json,sys
from korix_adapter.stratus_validate import run
source,mode=sys.argv[1:];calls=[];value='broken';native=0;summary=0;sets=0;observes=0;clock_value=[0.]
class C:
 def call(self,name,args):
  global value,native,summary,sets,observes
  calls.append((name,dict(args)))
  if name=='llm':
   if 'prompt' in args:
    summary+=1
    return {'ok':False} if mode=='summary-unknown' else {'ok':True,'output':'Complete authored diagnosis/reflection, not grader truth'}
   native+=1
   names=['submit_diagnosis','set_env','submit','set_env','submit']
   name=names[native-1];params={'component':'app','cause':'candidate'} if name=='submit_diagnosis' else {'key':'APP_MODE','value':'wrong' if native==2 else 'ok'} if name=='set_env' else {}
   return {'ok':True,'output':json.dumps({'role':'assistant','content':'','tool_calls':[{'id':str(native),'type':'function','function':{'name':name,'arguments':json.dumps(params)}}]})}
  if name=='app_status' and mode=='status-unknown':return {'ok':True,'output':'{}'}
  if name=='app_status':return {'ok':True,'output':json.dumps({'running':True,'status':'running'})}
  if name=='http_get':
   observes+=1
   if mode=='deadline':clock_value[0]=2001
   if mode=='unknown' and observes==2:return {'ok':True,'output':'{}'}
   return {'ok':True,'output':json.dumps({'status':200 if value=='ok' else 503,'body':'app','truncated':False})}
  if name=='get_env':return {'ok':True,'output':'APP_MODE='+value+'\n'}
  if name=='set_env':
   sets+=1
   if mode=='rollback-unknown' and sets==2:return {'ok':False}
   value=args['value'];return {'ok':True,'output':'changed'}
  return {'ok':True,'output':'accepted, not grader truth'}
tools=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','app_status','http_get','submit_diagnosis','submit']]
if mode=='badcatalog':tools.append({'name':'restart_app','description':'restart','inputSchema':{}})
try:r=asyncio.run(run(C(),'App broken',tools,source,{'path':'/','status':200},max_attempts=1 if mode=='exhausted' else 2,clock=lambda:clock_value[0]))
except (ValueError,RuntimeError):
 assert mode in ['unknown','rollback-unknown','summary-unknown','badcatalog','deadline','status-unknown'],(mode,calls)
 assert not any(n=='submit' for n,a in calls)
 if mode=='unknown':assert sets==1 and value=='wrong'
 if mode=='rollback-unknown':assert sets==2
 if mode=='summary-unknown':assert sets==0 and native==1
 if mode=='badcatalog':assert calls==[]
 if mode=='status-unknown':assert calls==[('app_status',{})] and observes==0
else:
 if mode=='exhausted':
  assert len(r['attempts'])==1 and r['attempts'][0]['weak_observations_passed'] is False and value=='wrong' and sets==1 and summary==1 and calls[-1][0]=='submit'
  raise SystemExit(0)
 assert mode=='pass',mode
 assert len(r['attempts'])==2 and summary==2 and value=='ok' and r['repair_passed'] is None
 assert [a['value'] for n,a in calls if n=='set_env']==['wrong','broken','ok']
 assert sum(n=='submit' for n,a in calls)==1 and calls[-1][0]=='submit'
'''
  for mode in ['pass','unknown','rollback-unknown','summary-unknown','badcatalog','deadline','status-unknown','exhausted']:
   p=subprocess.run([python,'-c',code,source,mode],capture_output=True,text=True,timeout=15,cwd=pathlib.Path(__file__).parent)
   self.assertEqual(p.returncode,0,p.stdout+p.stderr)
