import os,pathlib,subprocess,unittest
class PreflightTests(unittest.TestCase):
 def test_actual_two_call_preflight_refusal_and_invalid_tool(self):
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not source or not python:self.skipTest('exact dependency environment required')
  code=r'''
import sys,types
from korix_adapter.stratus_preflight import run
source,mode=sys.argv[1:];calls=[]
class B:
 def inference(self,*args,**kwargs):
  calls.append((args,kwargs))
  if mode=='refused':raise RuntimeError('controller reservation denied')
  if len(calls)==1:return types.SimpleNamespace(content='ok')
  return types.SimpleNamespace(tool_calls=[{'name':'preflight_echo','args':{'value':'wrong' if mode=='invalid' else 'ok'}}])
try:r=run(source,B())
except RuntimeError:
 assert mode in ['refused','invalid']
 assert len(calls)==(1 if mode=='refused' else 2)
else:
 assert mode=='pass' and len(calls)==2 and r['repair_passed'] is None
 assert calls[0][0]==('say ok',) and len(calls[1][1]['tools'])==1
'''
  for mode in ['pass','refused','invalid']:
   p=subprocess.run([python,'-c',code,source,mode],capture_output=True,text=True,timeout=10,cwd=pathlib.Path(__file__).parent);self.assertEqual(p.returncode,0,p.stdout+p.stderr)
