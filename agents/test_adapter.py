import io
import json
import unittest
from korix_adapter.channel import Channel
from korix_adapter.mcp import MCPServer

TOOLS = [{"name": "service_status", "description": "Observe scoped service", "inputSchema": {"type": "object", "properties": {"service": {"type": "string"}}, "required": ["service"]}}]
class AdapterTests(unittest.TestCase):
    def server(self, reply='{"ok":true,"output":"running"}\n'):
        self.sent = io.StringIO()
        return MCPServer(Channel(io.StringIO(reply), self.sent), TOOLS)
    def req(self, method, params=None):
        return {"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}
    def init(self, s):
        s.handle(self.req("initialize", {"protocolVersion": "2025-06-18"}))
        s.handle({"jsonrpc": "2.0", "method": "notifications/initialized"})
    def test_non_object_empty_args_refused(self):
        sent=io.StringIO();c=Channel(io.StringIO(),sent)
        with self.assertRaises(ValueError):c.call('service_status',[])
        self.assertEqual(sent.getvalue(),'')
    def test_tool_transport(self):
        s=self.server();self.init(s)
        self.assertEqual(s.handle(self.req("tools/list"))["result"]["tools"],TOOLS)
        r=s.handle(self.req("tools/call",{"name":"service_status","arguments":{"service":"api"}}))
        self.assertFalse(r["result"]["isError"])
        self.assertEqual(json.loads(self.sent.getvalue()),{"tool":"service_status","args":{"service":"api"}})
    def test_forbidden_tool_never_dispatched(self):
        s=self.server();self.init(s)
        for name in ["shell","llm","docker","reset","evaluator"]:
            self.assertIn("error",s.handle(self.req("tools/call",{"name":name})))
        self.assertEqual(self.sent.getvalue(),"")
    def test_init_and_unknown_protocol(self):
        s=self.server()
        self.assertIn("error",s.handle(self.req("tools/list")))
        self.assertEqual(s.handle(self.req("initialize",{"protocolVersion":"future"}))["result"]["protocolVersion"],"2025-06-18")
    def test_initialize_notification_cannot_skip_negotiation(self):
        s=self.server();s.handle({"jsonrpc":"2.0","method":"notifications/initialized"})
        self.assertIn("error",s.handle(self.req("tools/list")))
    def test_unhashable_tool_refused(self):
        s=self.server();self.init(s)
        self.assertIn("error",s.handle(self.req("tools/call",{"name":[]})))
    def test_notifications_cannot_mutate(self):
        s=self.server();self.init(s)
        self.assertIsNone(s.handle({"jsonrpc":"2.0","method":"tools/call","params":{"name":"service_status"}}))
        self.assertEqual(self.sent.getvalue(),"")
    def test_denial_and_unknown_channel_fail_closed(self):
        for reply in ['{"ok":false,"error":"denied"}\n','{"looks_ok":true}\n','']:
            s=self.server(reply);self.init(s)
            self.assertTrue(s.handle(self.req("tools/call",{"name":"service_status"}))["result"]["isError"])
    def test_stdio_roundtrip(self):
        s=self.server();inp=[self.req("initialize",{"protocolVersion":"2024-11-05"}),{"jsonrpc":"2.0","method":"notifications/initialized"},self.req("tools/list")]
        out=io.StringIO();s.serve(io.StringIO(''.join(json.dumps(x)+'\n' for x in inp)),out)
        self.assertEqual(len(out.getvalue().splitlines()),2)
    def test_bad_frames(self):
        s=self.server();out=io.StringIO();s.serve(io.StringIO('bad\n'),out)
        self.assertEqual(json.loads(out.getvalue())["error"]["code"],-32700)
        with self.assertRaises(ValueError):s.serve(io.StringIO('x'*1048577),io.StringIO())
    def test_broken_channel_stays_closed(self):
        sent=io.StringIO();c=Channel(io.StringIO('bad\n{"ok":true}\n'),sent)
        for _ in range(2):
            with self.assertRaises(RuntimeError):c.call("service_status")
        self.assertEqual(len(sent.getvalue().splitlines()),1)


class AdapterProcessTests(unittest.TestCase):
    def test_real_subprocess_separate_mcp_and_controller_pipes(self):
        import os
        import subprocess
        import sys
        import tempfile
        import threading
        from pathlib import Path
        with tempfile.TemporaryDirectory() as d:
            catalog=Path(d)/'tools.json';catalog.write_text(json.dumps(TOOLS))
            response_read,response_write=os.pipe();request_read,request_write=os.pipe()
            p=subprocess.Popen([sys.executable,'-m','korix_adapter','--read-fd',str(response_read),'--write-fd',str(request_write),'--catalog',str(catalog)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,pass_fds=(response_read,request_write),cwd=Path(__file__).resolve().parent)
            os.close(response_read);os.close(request_write)
            requests=[]
            def controller():
                with os.fdopen(request_read,'r') as reader,os.fdopen(response_write,'w') as writer:
                    requests.append(json.loads(reader.readline()))
                    writer.write('{"ok":true,"output":"running"}\n');writer.flush()
            thread=threading.Thread(target=controller);thread.start()
            messages=[{'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}},{'jsonrpc':'2.0','method':'notifications/initialized'},{'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':'service_status','arguments':{'service':'api'}}}]
            out,err=p.communicate(''.join(json.dumps(x)+'\n' for x in messages),timeout=5)
            thread.join(timeout=5)
            self.assertFalse(thread.is_alive());self.assertEqual(p.returncode,0,err)
            rows=[json.loads(x) for x in out.splitlines()]
            self.assertEqual(len(rows),2);self.assertEqual(rows[1]['result']['content'][0]['text'],'running')
            self.assertEqual(requests,[{'tool':'service_status','args':{'service':'api'}}])

if __name__=='__main__':unittest.main()


class GeminiSequencingTests(unittest.TestCase):
    def test_explicit_boolean_hint_only_and_serial_controller(self):
        for value in [True,False]:
            sent=io.StringIO();server=MCPServer(Channel(io.StringIO('{"ok":true,"output":"ok"}\n'),sent),TOOLS,gemini_wait_argument=True)
            server.negotiated=True;server.initialized=True
            response=server.handle({'jsonrpc':'2.0','id':1,'method':'tools/call','params':{'name':'service_status','arguments':{'service':'api','wait_for_previous':value}}})
            self.assertFalse(response['result']['isError'])
            self.assertEqual(json.loads(sent.getvalue()),{'tool':'service_status','args':{'service':'api'}})
        for value in [1,0,None,'true',[],{}]:
            sent=io.StringIO();server=MCPServer(Channel(io.StringIO(),sent),TOOLS,gemini_wait_argument=True);server.initialized=True
            response=server.handle({'jsonrpc':'2.0','id':1,'method':'tools/call','params':{'name':'service_status','arguments':{'wait_for_previous':value}}})
            self.assertIn('error',response);self.assertEqual(sent.getvalue(),'')
        collision=[{'name':'submit','inputSchema':{'properties':{'wait_for_previous':{'type':'string'}}}}]
        with self.assertRaises(ValueError):MCPServer(None,collision,gemini_wait_argument=True)

class StrictWireTests(unittest.TestCase):
 def test_duplicate_or_nonfinite_controller_receipts_close_transport(self):
  for raw in ['{"ok":false,"ok":true,"output":"accepted"}','{"ok":true,"output":"first","output":"second"}','{"ok":true,"unknown":1e999}']:
   sent=io.StringIO();c=Channel(io.StringIO(raw+'\n{"ok":true}\n'),sent)
   for _ in range(2):
    with self.assertRaises(RuntimeError):c.call('submit',{})
   self.assertEqual(len(sent.getvalue().splitlines()),1)
 def test_duplicate_mcp_arguments_or_nonfinite_values_never_dispatch(self):
  for raw in ['{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"service_status","arguments":{"service":"db","service":"api"}}}', '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"service_status","arguments":{"service":1e999}}}']:
   sent=io.StringIO();s=MCPServer(Channel(io.StringIO(),sent),TOOLS);s.initialized=True;out=io.StringIO();s.serve(io.StringIO(raw+'\n'),out)
   self.assertEqual(json.loads(out.getvalue())['error']['code'],-32700);self.assertEqual(sent.getvalue(),'')

class TerminalControllerTests(unittest.TestCase):
 def test_refusal_and_terminal_submit_close_raw_channel(self):
  for tool,raw in [('app_status','{"ok":false,"error":"refused"}\n'),('submit','{"ok":true,"output":"accepted"}\n')]:
   sent=io.StringIO();c=Channel(io.StringIO(raw+'{"ok":true}\n'),sent)
   c.call(tool,{})
   with self.assertRaises(RuntimeError):c.call('set_env',{'key':'MODE','value':'ok'})
   self.assertEqual(len(sent.getvalue().splitlines()),1);self.assertTrue(c.closed)
 def test_diagnosis_submission_keeps_repair_channel_open(self):
  sent=io.StringIO();c=Channel(io.StringIO('{"ok":true,"output":"recorded"}\n{"ok":true,"output":"accepted"}\n'),sent)
  c.call('submit_diagnosis',{'component':'app','cause':'config'});self.assertFalse(c.closed)
  c.call('submit',{});self.assertTrue(c.closed);self.assertEqual(len(sent.getvalue().splitlines()),2)
 def test_unexpected_write_exception_latches_unknown(self):
  class Writer:
   def __init__(self):self.calls=0
   def write(self,raw):self.calls+=1;raise TypeError('unexpected writer failure')
  w=Writer();c=Channel(io.StringIO('{"ok":true}\n'),w)
  for _ in range(2):
   with self.assertRaises(RuntimeError):c.call('set_env',{'key':'MODE','value':'ok'})
  self.assertTrue(c.closed);self.assertEqual(w.calls,1)
