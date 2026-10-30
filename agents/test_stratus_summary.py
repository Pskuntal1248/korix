import os,pathlib,subprocess,unittest
class SummaryTests(unittest.TestCase):
 def test_actual_helper_and_graph_summary_share_channel_no_hidden_truth(self):
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('exact graph dependency/source required')
  code=r'''
import asyncio,json,sys
from korix_adapter.stratus import run_stages
source,mode=sys.argv[1:];calls=[];n=0
class C:
 def call(self,tool,args):
  global n
  calls.append(tool)
  if tool=='llm':
   n+=1
   if 'prompt' in args:
    assert n==2 and 'potential fault location and causes' in args['prompt'].lower() and 'diagnosis' in args['prompt'].lower()
    assert 'private-hidden-grader' not in args['prompt']
    return {'ok':False} if mode=='refuse' else {'ok':True,'output':'Observed config fault, authored model summary only'}
   if n==3:assert 'authored model summary' in args['messages']
   name='submit_diagnosis' if n==1 else 'submit'
   return {'ok':True,'output':json.dumps({'role':'assistant','content':'','tool_calls':[{'id':str(n),'type':'function','function':{'name':name,'arguments':'{}'}}]})}
  return {'ok':True,'output':'recorded; correctness withheld'}
tools=[{'name':name,'description':name,'inputSchema':{}} for name in ['submit_diagnosis','submit']]
try:r=asyncio.run(run_stages(C(),'Complete symptom',tools,source,summarize_diagnosis=True))
except RuntimeError:
 assert mode=='refuse' and calls==['llm','submit_diagnosis','llm']
else:assert mode=='pass' and r['diagnosis_summary_enabled'] and calls==['llm','submit_diagnosis','llm','llm','submit']
'''
  for mode in ['pass','refuse']:
   p=subprocess.run([python,'-c',code,source,mode],capture_output=True,text=True,timeout=15,cwd=pathlib.Path(__file__).parent)
   self.assertEqual(p.returncode,0,p.stdout+p.stderr)
