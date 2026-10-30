import json,os,tempfile,unittest,hashlib
from pathlib import Path
class FullPackageTests(unittest.TestCase):
 def test_small_gemini_and_codex_contexts(self):
  from korix_adapter.gemini_package import prepare as gemini
  from korix_adapter.codex_package import prepare as codex
  with tempfile.TemporaryDirectory() as temp:
   root=Path(temp);catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'Submit','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]))
   base='python-node@sha256:'+'a'*64
   a=gemini(None,catalog,base,root/'gemini',controller_generation=True,build_download=True)
   b=codex(catalog,Path(__file__).parent/'adapter-image/CODEX-LICENSE',Path(__file__).parent/'adapter-image/CODEX-NOTICE',base,root/'codex',controller_generation=True)
   for context in [a,b]:
    self.assertLess(sum(p.stat().st_size for p in context.rglob('*') if p.is_file()),8<<20)
    m=json.loads((context/'manifest.json').read_text());self.assertFalse(m['verified_container']);self.assertTrue(m['fixed_vendor_download_at_build'])
    for name,sha in m['files'].items():self.assertEqual(hashlib.sha256((context/name).read_bytes()).hexdigest(),sha)
    self.assertFalse(list(context.rglob('__pycache__')))
 def test_gemini_actual_source_and_archive_when_available(self):
  source=os.environ.get('KORIX_GEMINI_PACKAGE')
  if not source:self.skipTest('reviewed package required')
  from korix_adapter.gemini_client import verify
  self.assertEqual(len(list(verify(source).rglob('*.json')))>0,True)
if __name__=='__main__':unittest.main()
