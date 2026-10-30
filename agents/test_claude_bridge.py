import copy,json,unittest
from korix_adapter.claude_bridge import ClaudeBridge
CAT=[{'name':'submit','description':'Submit','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]
def request():return {'model':'korix-controller','max_tokens':1024,'system':[{'type':'text','text':'client context','cache_control':{'type':'ephemeral'}}],'messages':[{'role':'user','content':'repair task'}],'tools':[{'name':'mcp__korix__submit','description':'Submit','input_schema':CAT[0]['inputSchema']}],'stream':True,'tool_choice':{'type':'auto','disable_parallel_tool_use':True}}
class ClaudeBridgeTests(unittest.TestCase):
 def bridge(self):
  b=ClaudeBridge('/not-used',CAT,1024);self.calls=[]
  def complete(r):self.calls.append(r);return {'id':'msg1','choices':[{'message':{'tool_calls':[{'id':'call1','type':'function','function':{'name':'submit','arguments':'{}'}}]}}]}
  b.native.complete=complete;return b
 def test_documented_schema_original_text_and_exact_pairs(self):
  b=self.bridge();r=request();r['messages'] += [{'role':'assistant','content':[{'type':'text','text':'reason note'},{'type':'tool_use','id':'old','name':'mcp__korix__submit','input':{}}]},{'role':'user','content':[{'type':'tool_result','tool_use_id':'old','content':[{'type':'text','text':'receipt'}],'is_error':True}]}]
  result=b.complete(r);self.assertEqual(result['content'][0]['name'],'mcp__korix__submit');wire=json.dumps(self.calls[0]);self.assertIn('client context',wire);self.assertIn('cache_control',wire);self.assertIn('repair task',wire);self.assertIn('reason note',wire);self.assertIn('receipt',wire);self.assertIn('is_error',wire)
 def test_unknown_fields_tools_thinking_helpers_context_edits_refuse(self):
  b=self.bridge()
  for change in [{'thinking':{'type':'enabled','budget_tokens':1024}},{'model':'other'},{'max_tokens':2048},{'tool_choice':{'type':'auto'}},{'tools':[]},{'messages':[{'role':'user','content':'task'},{'role':'user','content':'new instruction'}]}]:
   r=request();r.update(change)
   with self.assertRaises(ValueError):b.complete(r)
  self.assertFalse(self.calls)
 def test_unpaired_tool_result_and_partial_call_refuse(self):
  b=self.bridge()
  for message in [{'role':'user','content':[{'type':'tool_result','tool_use_id':'unknown','content':'data'}]},{'role':'assistant','content':[{'type':'tool_use','id':'old','name':'mcp__korix__submit','input':{}}]}]:
   r=request();r['messages'].append(message)
   with self.assertRaises(ValueError):b.complete(r)
  self.assertFalse(self.calls)
if __name__=='__main__':unittest.main()
