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
  with patch.object(sys,'argv',[str(SCRIPT),'--real-docker','--exclusive-experiment','--accept-build-resource-limits','--capacity-evidence','/private/fresh.json']),patch('subprocess.run',run),patch.dict(os.environ,{'KORIX_REAL_MODEL_APPROVED':'yes','OPENROUTER_API_KEY':'must-not-pass','KORIX_RUN_LIVE_OPENCODE':'1','GOFLAGS':'-tags=realmodel'}):runpy.run_path(str(SCRIPT),run_name='__main__')
  self.assertEqual(calls[-1][1]['env']['KORIX_LIVE_CAPACITY_EVIDENCE'],'/private/fresh.json');self.assertEqual(calls[-1][1]['env']['KORIX_LIVE_EXCLUSIVE_EXPERIMENT'],'1');self.assertEqual(len(calls),3);args,kw=calls[-1];self.assertIn('dockerlive',args);self.assertNotIn('realmodel',args);self.assertNotIn('KORIX_REAL_MODEL_APPROVED',kw['env']);self.assertNotIn('OPENROUTER_API_KEY',kw['env']);self.assertNotIn('GOFLAGS',kw['env']);self.assertFalse(any('prune' in ' '.join(a) for a,k in calls))
 def test_missing_or_mixed_capacity_consent_refuses_before_any_subprocess(self):
  for flags in [[],['--exclusive-experiment','--accept-build-resource-limits'],['--exclusive-experiment','--accept-build-resource-limits','--capacity-probe-image-id','sha256:'+'a'*64],['--exclusive-experiment','--accept-build-resource-limits','--capacity-evidence','/private/fresh.json','--capacity-probe-image-id','sha256:'+'a'*64,'--confirm-capacity-readonly-helper']]:
   with patch.object(sys,'argv',[str(SCRIPT),'--real-docker',*flags]),patch('subprocess.run') as run:
    with self.assertRaises(SystemExit):runpy.run_path(str(SCRIPT),run_name='__main__')
    run.assert_not_called()
 def test_helper_only_explicit_flags_not_ambient_settings(self):
  calls=[]
  with patch.object(sys,'argv',[str(SCRIPT),'--real-docker','--exclusive-experiment','--accept-build-resource-limits','--capacity-probe-image-id','sha256:'+'a'*64,'--confirm-capacity-readonly-helper']),patch('subprocess.run',lambda args,**kw:calls.append((args,kw))),patch.dict(os.environ,{'KORIX_LIVE_CAPACITY_EVIDENCE':'/unapproved','GH_TOKEN':'private'}):runpy.run_path(str(SCRIPT),run_name='__main__')
  env=calls[-1][1]['env'];self.assertEqual(env['KORIX_LIVE_CAPACITY_PROBE_IMAGE_ID'],'sha256:'+'a'*64);self.assertNotIn('KORIX_LIVE_CAPACITY_EVIDENCE',env);self.assertNotIn('GH_TOKEN',env)
if __name__=='__main__':unittest.main()
