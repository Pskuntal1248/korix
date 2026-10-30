import contextlib,http.client,json,threading,unittest
from unittest.mock import patch
from korix_adapter.anthropic_passthrough import AnthropicPassthrough
class NativePassthroughTests(unittest.TestCase):
 def test_raw_body_metadata_bearer_and_settlement_refusal(self):
  calls=[];refused=[False]
  class C:
   def call(self,name,args):
    calls.append((name,json.loads(args['anthropic'])))
    return {'ok':False} if refused[0] else {'ok':True,'output':'event: message_stop\ndata: {"type":"message_stop"}\n\n'}
  @contextlib.contextmanager
  def controller(path):yield C()
  bridge=AnthropicPassthrough('/private/controller.sock','anthropic/claude-sonnet-4','exact-beta','beta=true','2023-06-01');server=bridge.server();thread=threading.Thread(target=server.serve_forever,daemon=True);thread.start()
  try:
   with patch('korix_adapter.anthropic_passthrough.controller',controller):
    raw='{"model":"anthropic/claude-sonnet-4", "private":"exact $body"}'
    headers={'Authorization':'Bearer '+bridge.bearer,'Content-Type':'application/json','Anthropic-Beta':'exact-beta','Anthropic-Version':'2023-06-01'}
    def post():
     connection=http.client.HTTPConnection('127.0.0.1',server.server_port,timeout=5);connection.request('POST','/v1/messages?beta=true',raw,headers);r=connection.getresponse();data=r.read();connection.close();return r.status,data
    code,data=post();self.assertEqual(code,200);self.assertTrue(data.startswith(b'event:'));self.assertEqual(calls[0][1]['body'],raw);self.assertEqual(calls[0][1]['beta'],'exact-beta')
    refused[0]=True;code,data=post();self.assertEqual(code,400);self.assertNotIn(b'event:',data)
    headers['Authorization']='Bearer wrong';code,data=post();self.assertEqual(code,401);self.assertEqual(len(calls),2)
  finally:server.shutdown();server.server_close();thread.join(timeout=2)
