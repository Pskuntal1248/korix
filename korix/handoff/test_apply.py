import hashlib,json,pathlib,shutil,subprocess,sys,tempfile,unittest
class PreservingApplyTests(unittest.TestCase):
 def test_conflict_aborts_all_and_clean_apply_is_repeatable(self):
  source=pathlib.Path(__file__).resolve().parent.parent;manifest=json.loads((source/'handoff/changes.json').read_text());baseline=pathlib.Path('/tmp/korix-published-27')
  if not baseline.is_dir():self.skipTest('frozen baseline not available')
  with tempfile.TemporaryDirectory() as d:
   target=pathlib.Path(d)/'repo';shutil.copytree(baseline,target,ignore=shutil.ignore_patterns('__pycache__','*.pyc'))
   item=next(x for x in manifest if x['baseline_sha256']);p=target/item['path'];original=p.read_bytes();p.write_bytes(original+b'\nLOCAL USER EDIT\n');(target/'user-only.txt').write_text('keep')
   cmd=[sys.executable,str(source/'handoff/apply.py'),'--repo',str(target),'--apply'];r=subprocess.run(cmd,capture_output=True,text=True);self.assertEqual(r.returncode,2,r.stdout+r.stderr);self.assertTrue(p.read_bytes().endswith(b'LOCAL USER EDIT\n'));self.assertEqual((target/'user-only.txt').read_text(),'keep')
   added=next(x for x in manifest if x['baseline_sha256'] is None);self.assertFalse((target/added['path']).exists());p.write_bytes(original)
   r=subprocess.run(cmd,capture_output=True,text=True);self.assertEqual(r.returncode,0,r.stdout+r.stderr)
   for x in manifest:self.assertEqual(hashlib.sha256((target/x['path']).read_bytes()).hexdigest(),x['sha256'])
   r=subprocess.run(cmd,capture_output=True,text=True);self.assertEqual(r.returncode,0,r.stdout+r.stderr);self.assertIn('0 files',r.stdout)
