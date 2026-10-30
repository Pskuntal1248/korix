import hashlib,json,pathlib,tempfile,unittest
from korix_adapter.claude_package import prepare
class ClaudePackageTests(unittest.TestCase):
 def test_offline_operator_binary_and_native_entrypoint_no_key(self):
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);binary=root/'official-fixture';binary.write_bytes(b'offline fixture not vendor');catalog=root/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'submit','inputSchema':{}}]));sha=hashlib.sha256(binary.read_bytes()).hexdigest()
   out=prepare(binary,sha,catalog,'python@sha256:'+'a'*64,root/'out',reply_tokens=32000)
   docker=(out/'Dockerfile').read_text();self.assertIn('--anthropic-native',(out/'launch.py').read_text());self.assertIn('claude_launch',(out/'launch.py').read_text());self.assertNotIn('API_KEY',docker);self.assertFalse(json.loads((out/'manifest.json').read_text())['actual_docker_verified'])
   with self.assertRaises(ValueError):prepare(binary,'0'*64,catalog,'python@sha256:'+'a'*64,root/'bad')

class ClaudeProfileTests(unittest.TestCase):
 def test_runtime_limits_from_controller(self):
  from korix_adapter.claude_profile import launch_args
  e=['python','--timeout','300','--opencode-max-tokens','512'];env={'KORIX_PRODUCT_PROFILE':'sregym-claudecode','KORIX_NATIVE_ENVELOPE':'full-client','KORIX_AGENT_SECONDS':'900','KORIX_MODEL_MAX_TOKENS':'32000','KORIX_AGENT_MAX_STEPS':'1000'}
  self.assertEqual(launch_args(e,env),['python','--timeout','900.0','--opencode-max-tokens','32000']);self.assertEqual(e[2],'300')
  with self.assertRaises(ValueError):launch_args(e,{})
