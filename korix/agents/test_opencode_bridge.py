import copy,json,unittest
from unittest.mock import Mock
from korix_adapter.opencode_bridge import OpenCodeBridge
CAT=[{'name':'submit','description':'Submit','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]
def request():return {'model':'korix-controller','max_tokens':100,'messages':[{'role':'system','content':'complete client context'},{'role':'user','content':'complete task'}],'tools':[{'type':'function','function':{'name':'korix_submit','description':'Submit','parameters':CAT[0]['inputSchema']}}],'tool_choice':'auto','stream':True,'stream_options':{'include_usage':True}}
class BridgeTests(unittest.TestCase):
 def test_exact_mapping_and_full_context(self):
  bridge=OpenCodeBridge('/unused',CAT,100);seen=[]
  def complete(r):
   seen.append(r);return {'id':'x','created':1,'choices':[{'message':{'tool_calls':[{'id':'one','type':'function','function':{'name':'submit','arguments':'{}'}}]}}]}
  bridge.native.complete=complete
  result=bridge.complete(request());self.assertEqual(result['choices'][0]['message']['tool_calls'][0]['function']['name'],'korix_submit')
  initial=json.loads(seen[0]['messages'][0]['content']);self.assertEqual(initial,{'client_context':'complete client context','task':'complete task'})
 def test_bad_shapes_refuse_before_controller(self):
  bridge=OpenCodeBridge('/unused',CAT,100);bridge.native.complete=Mock(side_effect=AssertionError('controller contacted'))
  for key,value in [('model','other'),('max_tokens',101),('max_tokens',True),('stream',False),('stream_options',{}),('stream_options',{'include_usage':1}),('tools',[]),('messages',[{'role':'user','content':'title'}]),('temperature',0)]:
   r=request();r[key]=value
   with self.assertRaises(ValueError):bridge.complete(r)
 def test_pair_mapping_not_truncation(self):
  bridge=OpenCodeBridge('/unused',CAT,100);seen=[]
  bridge.native.complete=lambda r:(seen.append(r) or {'id':'x','created':1,'choices':[{'message':{'tool_calls':[{'id':'two','type':'function','function':{'name':'submit','arguments':'{}'}}]}}]})
  r=request();r['messages'] += [{'role':'assistant','content':'','tool_calls':[{'id':'one','type':'function','function':{'name':'korix_submit','arguments':'{}'}}]},{'role':'tool','content':'full output','tool_call_id':'one'}]
  bridge.complete(r);self.assertEqual(seen[0]['messages'][1]['tool_calls'][0]['function']['name'],'submit');self.assertEqual(seen[0]['messages'][2]['content'],'full output')
  r=request();r['messages'][0]['content']='a'*17000
  with self.assertRaises(ValueError):bridge.complete(r)
if __name__=='__main__':unittest.main()

class HTTPRefusalTests(unittest.TestCase):
 def test_refused_http_never_contacts_controller(self):
  import threading,urllib.request,urllib.error
  bridge=OpenCodeBridge('/must-not-connect',CAT,100);server=bridge.server();thread=threading.Thread(target=server.serve_forever);thread.start()
  try:
   url='http://127.0.0.1:'+str(server.server_port)+'/v1/chat/completions'
   for raw in [b'{"model":"x","model":"y"}',json.dumps(dict(request(),model='wrong')).encode(),json.dumps({k:v for k,v in request().items() if k!='tools'}).encode()]:
    with self.assertRaises(urllib.error.HTTPError) as caught:urllib.request.urlopen(urllib.request.Request(url,data=raw,headers={'Content-Type':'application/json'}),timeout=2)
    self.assertEqual(caught.exception.code,400)
  finally:server.shutdown();server.server_close();thread.join()

class LauncherConfigTests(unittest.TestCase):
 def test_default_deny_and_fixed_local_config(self):
  from korix_adapter.opencode_client import configuration
  c=configuration(CAT,'/private/controller.sock','http://127.0.0.1:12345/v1',100,'/fixed/modules','/fixed/catalog.json')
  self.assertEqual(c['tools'],{'*':False,'korix_submit':True})
  self.assertEqual(c['permission'],{'*':'deny','korix_submit':'allow'})
  self.assertEqual(c['provider']['local']['models']['korix-controller']['limit']['output'],100)
  for endpoint in ['https://external.test/v1','http://127.0.0.1:12345/v1?key=anything','http://user@127.0.0.1:12345/v1']:
   with self.assertRaises(ValueError):configuration(CAT,'/p',endpoint,100,'/modules','/catalog')

class InventoryOrderTests(unittest.TestCase):
 def test_complete_tools_can_reorder_but_not_duplicate(self):
  cat=CAT+[{'name':'get_env','description':'Inspect','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]
  bridge=OpenCodeBridge('/unused',cat,100)
  bridge.native.complete=lambda r:{'id':'x','created':1,'choices':[{'message':{'tool_calls':[{'id':'one','type':'function','function':{'name':'submit','arguments':'{}'}}]}}]}
  r=request();r['tools'].append({'type':'function','function':{'name':'korix_get_env','description':'Inspect','parameters':cat[1]['inputSchema']}});r['tools'].reverse()
  bridge.complete(r)
  r['tools'][0]=r['tools'][1]
  with self.assertRaises(ValueError):bridge.complete(r)
