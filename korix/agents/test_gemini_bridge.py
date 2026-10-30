import copy,json,unittest
from unittest.mock import Mock
from korix_adapter.gemini_bridge import GeminiBridge,WAIT
CAT=[{'name':'submit','description':'Submit','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]
def request():
 schema=copy.deepcopy(CAT[0]['inputSchema']);schema['properties']['wait_for_previous']=WAIT
 return {'contents':[{'role':'user','parts':[{'text':'full context'},{'text':'complete task'}]}],'systemInstruction':{'role':'user','parts':[{'text':'full original system instructions'*1000}]},'tools':[{'functionDeclarations':[{'name':'mcp_korix_submit','description':'Submit','parametersJsonSchema':schema}]}],'generationConfig':{'temperature':1,'topP':.95,'topK':64,'thinkingConfig':{'includeThoughts':True,'thinkingBudget':8192}}}
class GeminiTests(unittest.TestCase):
 def bridge(self):
  b=GeminiBridge('/unused',CAT);self.seen=[];b.native.complete=lambda r:(self.seen.append(r) or {'choices':[{'message':{'tool_calls':[{'id':'new','type':'function','function':{'name':'submit','arguments':'{}'}}]}}]});return b
 def test_full_context_pairing_and_aliases(self):
  b=self.bridge();r=request();r['contents'] += [{'role':'model','parts':[{'functionCall':{'id':'old','name':'mcp_korix_submit','args':{'wait_for_previous':True}},'thoughtSignature':'skip_thought_signature_validator'}]},{'role':'user','parts':[{'functionResponse':{'id':'old','name':'mcp_korix_submit','response':{'output':'complete tool result'}}}]}];original=copy.deepcopy(r)
  result=b.complete(r);self.assertEqual(original,r);initial=json.loads(self.seen[0]['messages'][0]['content']);self.assertEqual(initial['client_system'],r['systemInstruction']);self.assertEqual(self.seen[0]['messages'][2]['content'],'complete tool result');self.assertEqual(result['candidates'][0]['content']['parts'][0]['functionCall']['name'],'mcp_korix_submit');self.assertNotIn('usageMetadata',result)
 def test_bad_contract_refuses_before_inference(self):
  b=self.bridge();b.native.complete=Mock(side_effect=AssertionError('inference'))
  for key,value in [('generationConfig',{}),('tools',[]),('contents',[]),('extra',True)]:
   r=request();r[key]=value
   with self.assertRaises(ValueError):b.complete(r)
  r=request();r['systemInstruction']['parts'][0]['text']='x'*65536
  with self.assertRaises(ValueError):b.complete(r)
  r=request();r['contents'] += [{'role':'user','parts':[{'text':'unpaired later message'}]}]
  with self.assertRaises(ValueError):b.complete(r)
if __name__=='__main__':unittest.main()
