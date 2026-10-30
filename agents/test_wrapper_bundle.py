import tempfile,unittest
from pathlib import Path
from korix_adapter.wrapper_bundle import verify,prepare,FAMILIES
class WrapperBundleTests(unittest.TestCase):
 def test_exact_all_families_no_execution_and_atomic_copy(self):
  source=Path(__file__).parent/'upstream_sregym';data=verify(source);self.assertEqual(len(FAMILIES),15)
  with tempfile.TemporaryDirectory() as tmp:
   target=Path(tmp)/'out';prepare(source,target);self.assertEqual(verify(target),data)
   with self.assertRaises(ValueError):prepare(source,target)
   p=target/'clients/claudecode/claudecode_agent.py';p.write_text(p.read_text()+'\n# tampered\n')
   with self.assertRaises(ValueError):verify(target)
 def test_unlisted_file_and_symlink_rejected(self):
  source=Path(__file__).parent/'upstream_sregym'
  with tempfile.TemporaryDirectory() as tmp:
   target=Path(tmp)/'out';prepare(source,target);(target/'unexpected').write_text('x')
   with self.assertRaises(ValueError):verify(target)
   (target/'unexpected').unlink();(target/'link').symlink_to('/tmp')
   with self.assertRaises(ValueError):verify(target)
if __name__=='__main__':unittest.main()
