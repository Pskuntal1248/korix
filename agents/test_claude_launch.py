import hashlib,pathlib,tempfile,unittest
from korix_adapter.claude_launch import plan,execute
class ClaudeLaunchTests(unittest.TestCase):
 def test_fixed_gateway_mcp_no_secret_and_no_execution(self):
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d);binary=root/'claude';binary.write_text('not an actual vendor binary: offline configuration fixture');binary.chmod(0o500);python=root/'python';python.write_text('fixture');python.chmod(0o500);module=root/'korix_adapter';module.mkdir();(module/'__init__.py').write_text('')
   catalog=[{'name':'submit','description':'submit','inputSchema':{'type':'object','properties':{}}}]
   args=[binary,hashlib.sha256(binary.read_bytes()).hexdigest(),catalog,root/'private.sock',root,python,'http://127.0.0.1:12345','anthropic/claude-sonnet-4',300,20]
   r=plan(*args);self.assertFalse(r['execution_ready']);self.assertIsNone(r['spend_authority']);self.assertEqual(r['public_environment']['ANTHROPIC_API_KEY'],'');self.assertNotIn('ANTHROPIC_AUTH_TOKEN',r['public_environment']);self.assertNotIn('--dangerously-skip-permissions',r['argv']);self.assertIn('--strict-mcp-config',r['argv']);self.assertIn('--tools',r['argv'])
   with self.assertRaises(RuntimeError):execute(r)
   for index,value in [(6,'https://openrouter.ai/api'),(6,'http://127.0.0.1:12345/v1'),(7,'openai/gpt-4o-mini'),(8,float('inf')),(9,0),(1,'0'*64)]:
    bad=list(args);bad[index]=value
    with self.assertRaises(ValueError):plan(*bad)
