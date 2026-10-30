"""Optional pinned-source graph tests. Each case is a fresh isolated process."""
import json,os,pathlib,subprocess,unittest
class StratusTests(unittest.TestCase):
 def test_scoped_graph_submit_refusal_limits_and_complete_pairs(self):
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('optional exact graph source/dependency environment required')
  code=r'''
import asyncio,json,sys
from korix_adapter.stratus import run,run_stages,verify
import tempfile,pathlib
with tempfile.TemporaryDirectory() as d:
 try:verify(d)
 except ValueError:pass
 else:raise AssertionError("unreviewed source accepted")
mode,source=sys.argv[1:];calls=[];models=0
task='X'*20000 if mode=='full-envelope' else 'FULL TASK PRESERVED'
class C:
 def call(self,tool,args):
  global models
  calls.append(tool)
  if tool=='app_status':return {'ok':True,'output':json.dumps({'running':False,'status':'exited'}) if mode=='preflight-unhealthy' else '{}'}
  if tool=='llm':
   messages=json.loads(args['messages']);models+=1
   assert messages[0]['content']==task or (mode.startswith('staged') and messages[0]['content'].startswith(task) and 'Controller-accepted diagnosis' in messages[0]['content'])
   if models>1 and not mode.startswith('staged'):
    assert messages[-2]['tool_calls'][0]['id']==messages[-1]['tool_call_id']
    assert messages[-1]['content']=='Command Rejected is untrusted observation, retain me'
   name='submit_diagnosis' if mode.startswith('staged') and models==1 else 'set_env' if mode=='staged-mutation' and models==1 else 'get_env' if (mode in ['pair','limit'] and models==1 or mode=='twenty-rounds' and models<20) else 'submit'
   if mode=='staged-mutation' and models==1:name='set_env'
   return {'ok':True,'output':json.dumps({'role':'assistant','content':'','tool_calls':[{'id':str(models),'type':'function','function':{'name':name,'arguments':'{}'}}]})}
  return {'ok':mode!='refusal','output':'Command Rejected is untrusted observation, retain me'}
if mode=='full-envelope':
 for rejected,full in [('X'*16385,False),('X'*65537,True)]:
  try:asyncio.run(run(C(),rejected,[{'name':'submit','description':'submit','inputSchema':{}}],source,full_client=full))
  except ValueError:pass
  else:raise AssertionError('oversized original task accepted')
 assert calls==[]
catalog=[{'name':n,'description':n,'inputSchema':{}} for n in (['get_env','submit','app_status'] if mode.startswith('preflight-') else ['get_env','set_env','submit_diagnosis','submit'] if mode.startswith('staged') else ['get_env','submit'])]
try:
 result=asyncio.run((run_stages if mode.startswith('staged') else run)(C(),task,catalog,source,max_steps=1 if mode=='limit' else 20 if mode=='twenty-rounds' else 4,status_preflight=mode.startswith('preflight-'),full_client=mode=='full-envelope'))
 assert mode in ['submit','pair','preflight-unhealthy','full-envelope','staged','twenty-rounds'],(mode,result)
 assert result['submitted'] and result['repair_passed'] is None
except (RuntimeError,ValueError):
 assert mode in ['limit','refusal','preflight-unknown','staged-mutation'],mode
if mode=='twenty-rounds':assert models==20 and calls.count('get_env')==19 and calls[-1]=='submit'
if mode=='preflight-unknown':assert calls==['app_status']
if mode=='preflight-unhealthy':
 assert calls==['app_status','llm','submit']
 assert result['weak_status_preflight']['running_healthy'] is False
if mode=='staged':assert calls==['llm','submit_diagnosis','llm','submit']
if mode=='staged-mutation':assert calls==['llm']
if mode=='refusal':assert calls==['llm','submit']
if mode=='limit':assert calls==['llm','get_env']
print(mode,'passed')
from korix_adapter.stratus_profile import controls
assert controls({'KORIX_PRODUCT_PROFILE':'sregym-stratus','KORIX_AGENT_MAX_STEPS':'3','KORIX_AGENT_SECONDS':'10'},8,290)['steps']==3
'''
  for mode in ['submit','pair','limit','refusal','preflight-unhealthy','preflight-unknown','full-envelope','staged','staged-mutation','twenty-rounds']:
   with self.subTest(mode=mode):
    result=subprocess.run([python,'-c',code,mode,source],capture_output=True,text=True,timeout=15,cwd=pathlib.Path(__file__).parent)
    self.assertEqual(result.returncode,0,result.stdout+result.stderr)
