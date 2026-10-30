import os,pathlib,subprocess,unittest
class TrajectoryTests(unittest.TestCase):
 def test_actual_serializer_preserves_tool_ids_in_private_file(self):
  python=os.environ.get('KORIX_STRATUS_PYTHON');source=os.environ.get('KORIX_STRATUS_SOURCE')
  if not python or not source:self.skipTest('exact pinned source dependencies required')
  code=r'''
import sys,tempfile,pathlib,json,os
from korix_adapter.stratus_trajectory import save
from langchain_core.messages import AIMessage,ToolMessage
with tempfile.TemporaryDirectory() as d:
 root=pathlib.Path(d);messages=[AIMessage(content='',tool_calls=[{'id':'one','name':'get_env','args':{}}]),ToolMessage(content='private observation',tool_call_id='one',name='get_env')]
 result=save(sys.argv[1],[{'stage':'diagnosis','events':[{'messages':messages,'num_steps':1,'submitted':False}]}],root/'private','run-one')
 p=pathlib.Path(result['private_trajectory_file']);rows=[json.loads(line) for line in p.read_text().splitlines()]
 assert rows[-1]['messages'][1]['tool_call_id']=='one' and rows[-1]['messages'][0]['tool_calls'][0]['id']=='one'
 assert p.stat().st_mode&0o777==0o600 and p.parent.stat().st_mode&0o777==0o700
 assert result['public_share_allowed'] is False and result['event_count']==1
 try:save(sys.argv[1],[],root/'private','run-one')
 except ValueError:pass
 else:raise AssertionError('existing destination accepted')
'''
  p=subprocess.run([python,'-c',code,source],cwd=pathlib.Path(__file__).parent,capture_output=True,text=True,timeout=10);self.assertEqual(p.returncode,0,p.stdout+p.stderr)
