import os,runpy,sys,unittest
from pathlib import Path
from unittest.mock import patch
SCRIPT=Path(__file__).resolve().parents[1]/'scripts/verify-runtime.py'
class RuntimeCommandTests(unittest.TestCase):
 def test_requires_explicit_runtime_flag_no_effects(self):
  with patch.object(sys,'argv',[str(SCRIPT)]),patch('subprocess.run') as run:
   with self.assertRaises(SystemExit):runpy.run_path(str(SCRIPT),run_name='__main__')
   run.assert_not_called()
 def test_only_selected_nonpaid_real_docker_targets_ambient_flags_scrubbed(self):
  calls=[]
  def run(args,**kwargs):calls.append((args,kwargs))
  with patch.object(sys,'argv',[str(SCRIPT),'--real-docker']),patch('subprocess.run',run),patch.dict(os.environ,{'KORIX_REAL_MODEL_APPROVED':'yes','OPENROUTER_API_KEY':'must-not-pass','KORIX_RUN_LIVE_OPENCODE':'1','GOFLAGS':'-tags=realmodel'}):runpy.run_path(str(SCRIPT),run_name='__main__')
  self.assertEqual(len(calls),3);args,kw=calls[-1];self.assertIn('dockerlive',args);self.assertNotIn('realmodel',args);self.assertNotIn('KORIX_REAL_MODEL_APPROVED',kw['env']);self.assertNotIn('OPENROUTER_API_KEY',kw['env']);self.assertNotIn('GOFLAGS',kw['env']);self.assertFalse(any('prune' in ' '.join(a) for a,k in calls))
if __name__=='__main__':unittest.main()
