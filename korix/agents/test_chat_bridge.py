import json
import os
from pathlib import Path
import socket
import tempfile
import threading
import unittest
import urllib.request
import urllib.error
from korix_adapter.chat_bridge import ChatBridge, strict_json

CATALOG=[{'name':'get_env','description':'Scoped environment','inputSchema':{'type':'object','properties':{},'required':[],'additionalProperties':False}}]
def request():
    return {'model':'korix-controller','messages':[{'role':'user','content':'repair app'}],'tools':[{'type':'function','function':{'name':t['name'],'description':t['description'],'parameters':t['inputSchema']}} for t in CATALOG]}

class ChatBridgeTests(unittest.TestCase):
    def test_unsupported_modes_never_contact_controller(self):
        bridge=ChatBridge('/does-not-exist',CATALOG)
        for field,value in [('stream',True),('model','other-provider'),('tools',[]),('temperature',0),('max_tokens',200),('parallel_tool_calls',True),('tool_choice','required'),('endpoint','https://other'),('messages',[])]:
            req=request();req[field]=value
            with self.assertRaises(ValueError):bridge.complete(req)

    def test_duplicate_nonfinite_json_and_invalid_catalog_refuse(self):
        for raw in ['{"model":"a","model":"b"}','{"x":NaN}','{"x":Infinity}']:
            with self.assertRaises(ValueError):strict_json(raw)
        for catalog in [[],[{}],CATALOG+CATALOG]:
            with self.assertRaises(ValueError):ChatBridge('/absent',catalog)

    def test_nonprivate_socket_refuses_before_connect(self):
        with tempfile.TemporaryDirectory() as directory:
            path=str(Path(directory)/'controller.sock')
            with socket.socket(socket.AF_UNIX,socket.SOCK_STREAM) as controller:
                controller.bind(path);os.chmod(path,0o666)
                with self.assertRaises(RuntimeError):ChatBridge(path,CATALOG).complete(request())

    def test_real_local_http_to_private_controller_socket(self):
        with tempfile.TemporaryDirectory() as directory:
            path=str(Path(directory)/'controller.sock');controller=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);controller.bind(path);os.chmod(path,0o600);controller.listen(1)
            observed=[]
            def serve():
                connection,_=controller.accept()
                with connection,connection.makefile('r') as reader,connection.makefile('w') as writer:
                    observed.append(json.loads(reader.readline()))
                    writer.write(json.dumps({'ok':True,'output':json.dumps({'role':'assistant','content':'','tool_calls':[{'id':'one','type':'function','function':{'name':'get_env','arguments':'{}'}}]})})+'\n');writer.flush()
            worker=threading.Thread(target=serve);worker.start()
            server=ChatBridge(path,CATALOG).server();thread=threading.Thread(target=server.serve_forever);thread.start()
            try:
                endpoint='http://127.0.0.1:'+str(server.server_port)+'/v1/chat/completions'
                req=urllib.request.Request(endpoint,data=json.dumps(request()).encode(),headers={'Content-Type':'application/json'})
                with urllib.request.urlopen(req,timeout=3) as response:result=json.load(response)
                self.assertEqual(result['choices'][0]['message']['tool_calls'][0]['function']['name'],'get_env')
                self.assertNotIn('usage',result)
                worker.join(timeout=3);self.assertFalse(worker.is_alive())
                self.assertEqual(observed[0]['tool'],'llm')
                self.assertEqual(json.loads(observed[0]['args']['messages']),request()['messages'])
            finally:server.shutdown();server.server_close();thread.join();controller.close()
