import copy,json,unittest
from unittest.mock import Mock
from korix_adapter.copilot_bridge import CopilotBridge
CAT=[{'name':'submit','description':'Submit','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]
def request():
 return {'model':'korix-controller','max_tokens':1024,'messages':[{'role':'system','content':'complete client instructions'},{'role':'user','content':'complete task'}],'tools':[{'type':'function','function':{'name':'korix-submit','description':'Submit','parameters':CAT[0]['inputSchema']}}],'stream':True,'stream_options':{'include_usage':True},'temperature':0,'top_p':0.95,'frequency_penalty':0,'presence_penalty':0}
class CopilotTests(unittest.TestCase):
 def bridge(self):
  b=CopilotBridge('/unused',CAT,1024);self.seen=[]
  b.native.complete=lambda r:(self.seen.append(r) or {'id':'x','created':1,'choices':[{'message':{'tool_calls':[{'id':'new','type':'function','function':{'name':'submit','arguments':'{}'}}]}}]})
  return b
 def test_full_history_aliases_and_no_mutation(self):
  b=self.bridge();r=request();r['messages'] += [{'role':'assistant','content':None,'refusal':None,'tool_calls':[{'id':'old','type':'function','function':{'name':'korix-submit','arguments':'{}'}}]},{'role':'tool','tool_call_id':'old','content':'full result'}];original=copy.deepcopy(r)
  result=b.complete(r);self.assertEqual(r,original);self.assertEqual(result['choices'][0]['message']['tool_calls'][0]['function']['name'],'korix-submit')
  self.assertEqual(json.loads(self.seen[0]['messages'][0]['content']),{'client_context':'complete client instructions','task':'complete task'})
  self.assertEqual(self.seen[0]['messages'][1]['tool_calls'][0]['function']['name'],'submit');self.assertEqual(self.seen[0]['messages'][2]['content'],'full result')
 def test_invalid_contract_no_inference(self):
  b=self.bridge();b.native.complete=Mock(side_effect=AssertionError('inference'))
  for key,value in [('temperature',True),('top_p',1),('tools',[]),('model','other'),('max_tokens',1025),('stream',False),('extra',0)]:
   r=request();r[key]=value
   with self.assertRaises(ValueError):b.complete(r)
  for refusal in ['refused',False,1]:
   r=request();r['messages'].append({'role':'assistant','content':None,'refusal':refusal,'tool_calls':[]})
   with self.assertRaises(ValueError):b.complete(r)
 def test_controller_generation_is_explicit(self):
  from korix_adapter.copilot_client import run
  with self.assertRaises(ValueError):run('/not-executed','/unused')
if __name__=='__main__':unittest.main()
