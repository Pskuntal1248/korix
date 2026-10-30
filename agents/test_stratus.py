"""Optional pinned-source graph tests. Each case is a fresh isolated process."""
import json,os,pathlib,subprocess,unittest
class StratusTests(unittest.TestCase):
 def test_scoped_graph_submit_refusal_limits_and_complete_pairs(self):
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('optional exact graph source/dependency environment required')
  code=r'''
import asyncio,json,sys
from korix_adapter.stratus import run,verify
import tempfile,pathlib
with tempfile.TemporaryDirectory() as d:
 try:verify(d)
 except ValueError:pass
 else:raise AssertionError("unreviewed source accepted")
mode,source=sys.argv[1:];calls=[];models=0
class C:
 def call(self,tool,args):
  global models
  calls.append(tool)
  if tool=='llm':
   messages=json.loads(args['messages']);models+=1
   if models>1:
    assert messages[-2]['tool_calls'][0]['id']==messages[-1]['tool_call_id']
    assert messages[-1]['content']=='Command Rejected is untrusted observation, retain me'
   name='get_env' if mode in ['pair','limit'] and models==1 else 'submit'
   return {'ok':True,'output':json.dumps({'role':'assistant','content':'','tool_calls':[{'id':str(models),'type':'function','function':{'name':name,'arguments':'{}'}}]})}
  return {'ok':mode!='refusal','output':'Command Rejected is untrusted observation, retain me'}
catalog=[{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','submit']]
try:
 result=asyncio.run(run(C(),'FULL TASK PRESERVED',catalog,source,max_steps=1 if mode=='limit' else 4))
 assert mode in ['submit','pair'],(mode,result)
 assert result['submitted'] and result['repair_passed'] is None
except RuntimeError:
 assert mode in ['limit','refusal'],mode
if mode=='refusal':assert calls==['llm','submit']
if mode=='limit':assert calls==['llm','get_env']
print(mode,'passed')
from korix_adapter.stratus_profile import controls
assert controls({'KORIX_PRODUCT_PROFILE':'sregym-stratus','KORIX_AGENT_MAX_STEPS':'3','KORIX_AGENT_SECONDS':'10'},8,290)['steps']==3
'''
  for mode in ['submit','pair','limit','refusal']:
   with self.subTest(mode=mode):
    result=subprocess.run([python,'-c',code,mode,source],capture_output=True,text=True,timeout=15,cwd=pathlib.Path(__file__).parent)
    self.assertEqual(result.returncode,0,result.stdout+result.stderr)
