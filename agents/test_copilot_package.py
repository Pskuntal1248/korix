import hashlib,json,pathlib,tempfile,unittest
from unittest.mock import patch
from korix_adapter import copilot_package as package
class CopilotPackageTests(unittest.TestCase):
 def test_atomic_refusals_offline_context_and_hashes(self):
  with tempfile.TemporaryDirectory() as temp:
   root=pathlib.Path(temp);binary=root/'binary';binary.write_bytes(b'fixture-not-vendor');license=root/'LICENSE';license.write_text('test license');catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'Submit','inputSchema':{'type':'object'}}]));destination=root/'out'
   def build(**kw):
    values=dict(binary=binary,license_file=license,catalog_file=catalog,base='python@sha256:'+'a'*64,cap=1024,destination=destination,controller_generation=True);values.update(kw);return package.prepare(**values)
   for kw in [{},{'controller_generation':False},{'base':'python:latest'},{'cap':True}]:
    with self.assertRaises(ValueError):build(**kw)
    self.assertFalse(destination.exists())
   with patch.object(package,'BINARY_SHA256',hashlib.sha256(binary.read_bytes()).hexdigest()),patch.object(package,'BINARY_BYTES',binary.stat().st_size),patch.object(package,'LICENSE_SHA256',hashlib.sha256(license.read_bytes()).hexdigest()):
    build();small=build(binary=None,build_download=True,destination=root/'small')
    self.assertFalse((small/'copilot').exists());self.assertIn('RUN python3 -m korix_adapter.copilot_vendor',(small/'Dockerfile').read_text())
    with self.assertRaises(ValueError):build()
   manifest=json.loads((destination/'manifest.json').read_text());self.assertFalse(manifest['verified_container']);self.assertTrue(manifest['controller_generation_override'])
   for name,sha in manifest['files'].items():self.assertEqual(hashlib.sha256((destination/name).read_bytes()).hexdigest(),sha)
   self.assertFalse(list(destination.rglob('__pycache__')));self.assertIn('USER 65534:65534',(destination/'Dockerfile').read_text());self.assertNotIn('RUN ',(destination/'Dockerfile').read_text())
 def test_launcher_scrubs_secrets_and_pins_inventory(self):
  from korix_adapter import copilot_client as client
  import os,subprocess
  with tempfile.TemporaryDirectory() as temp:
   root=pathlib.Path(temp);binary=root/'binary';binary.write_bytes(b'fixture');catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'Submit','inputSchema':{'type':'object'}}]));calls=[]
   def execute(args,**kw):calls.append((args,kw));return subprocess.CompletedProcess(args,0,stdout='GitHub Copilot CLI 1.0.105.\n')
   with patch.object(client,'BINARY_SHA256',hashlib.sha256(binary.read_bytes()).hexdigest()),patch.object(client,'BINARY_BYTES',binary.stat().st_size),patch.object(client.subprocess,'run',execute),patch.dict(os.environ,{'KORIX_TASK':'Complete task','KORIX_MODEL_MAX_TOKENS':'1024','KORIX_CHAT_BASE_URL':'http://127.0.0.1:12345/v1','KORIX_CONTROLLER_SOCKET':'/private','GITHUB_TOKEN':'must-not-inherit','OPENAI_API_KEY':'must-not-inherit'}):
    self.assertEqual(client.run(str(binary),str(catalog),controller_generation=True),0)
   env=calls[1][1]['env'];self.assertNotIn('GITHUB_TOKEN',env);self.assertNotIn('OPENAI_API_KEY',env);self.assertEqual(env['COPILOT_OFFLINE'],'true');self.assertEqual(env['COPILOT_PROVIDER_MAX_OUTPUT_TOKENS'],'1024');self.assertIn('--available-tools=korix-submit',calls[1][0]);self.assertIn('--disable-builtin-mcps',calls[1][0])
if __name__=='__main__':unittest.main()
