"""Narrow local Chat Completions bridge to controller-native model transport.

Not a generic proxy: no endpoint, provider key, tools or model routing comes from
HTTP input. Streaming and vendor-specific APIs intentionally refuse. The socket
still reaches the authoritative controller broker and aggregate budget.
"""
import json
import socket
import os
import stat
import time
import uuid
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from .channel import Channel

def strict_json(raw):
    def pairs(items):
        result={}
        for key,value in items:
            if key in result:
                raise ValueError('duplicate JSON field')
            result[key]=value
        return result
    def invalid(value):
        raise ValueError('nonfinite JSON number')
    return json.loads(raw,object_pairs_hook=pairs,parse_constant=invalid)

class BoundedHTTPServer(ThreadingHTTPServer):
    daemon_threads=True
    def __init__(self,*args):
        self.slots=threading.BoundedSemaphore(4)
        super().__init__(*args)
    def process_request(self,request,address):
        if not self.slots.acquire(blocking=False):
            self.shutdown_request(request)
            return
        try:
            super().process_request(request,address)
        except BaseException:
            self.slots.release()
            raise
    def process_request_thread(self,request,address):
        try:
            super().process_request_thread(request,address)
        finally:
            self.slots.release()

class ChatBridge:
    def __init__(self, controller_socket, catalog, model_alias='korix-controller', full_client=False):
        if not isinstance(catalog,list) or not 1<=len(catalog)<=64:
            raise ValueError('bounded nonempty controller catalog required')
        names=set()
        for tool in catalog:
            if not isinstance(tool,dict) or set(tool)!={'name','description','inputSchema'} or not isinstance(tool['name'],str) or not tool['name'] or tool['name'] in names or not isinstance(tool['description'],str) or not isinstance(tool['inputSchema'],dict):
                raise ValueError('invalid controller catalog')
            names.add(tool['name'])
        self.history_limit=131072 if full_client else 32768
        self.socket_path = controller_socket
        self.catalog = catalog
        self.model_alias = model_alias

    def complete(self, request):
        if not isinstance(request, dict) or set(request) - {'model','messages','tools','tool_choice','stream','temperature','max_tokens','parallel_tool_calls'}:
            raise ValueError('unsupported request fields')
        if request.get('model') != self.model_alias or request.get('stream',False) is not False or request.get('parallel_tool_calls',False) is not False:
            raise ValueError('unsupported routing/streaming/parallel mode')
        if request.get('tool_choice','auto') != 'auto':
            raise ValueError('controller-fixed auto tool choice required')
        # Never accept generation settings that the controller cannot honor.
        if 'temperature' in request or 'max_tokens' in request:
            raise ValueError('generation bounds are controller-fixed')
        expected = [{'type':'function','function':{'name':t['name'],'description':t['description'],'parameters':t['inputSchema']}} for t in self.catalog]
        if request.get('tools') != expected:
            raise ValueError('controller-fixed tool schemas required')
        messages=request.get('messages')
        if not isinstance(messages,list) or not 1 <= len(messages) <= 32:
            raise ValueError('bounded message history required')
        for message in messages:
            if not isinstance(message,dict) or set(message)-{'role','content','tool_calls','tool_call_id'} or message.get('role') not in {'system','user','assistant','tool'} or not isinstance(message.get('content'),str):
                raise ValueError('native text message history required')
        raw=json.dumps(messages,separators=(',',':'))
        if len(raw.encode()) > self.history_limit:
            raise ValueError('history too large')
        info=os.lstat(self.socket_path)
        if not stat.S_ISSOCK(info.st_mode) or info.st_uid!=os.getuid() or info.st_mode & 0o077:
            raise RuntimeError('private owned controller socket required')
        with socket.socket(socket.AF_UNIX,socket.SOCK_STREAM) as connection:
            connection.settimeout(30)
            connection.connect(self.socket_path)
            with connection.makefile('r',encoding='utf-8') as reader,connection.makefile('w',encoding='utf-8') as writer:
                result=Channel(reader,writer).call('llm',{'messages':raw})
        if not result['ok']:
            raise RuntimeError('controller model request refused')
        response=strict_json(result.get('output',''))
        if not isinstance(response,dict) or len(response.get('tool_calls',[]))!=1:
            raise RuntimeError('controller model response invalid')
        # Token/cost accounting remains with the controller. Do not invent zero
        # usage for the client. An absent usage field means unknown here.
        response['role']='assistant'
        return {'id':'korix-'+uuid.uuid4().hex,'created':int(time.time()),'object':'chat.completion','model':self.model_alias,'choices':[{'index':0,'message':response,'finish_reason':'tool_calls'}]}

    def handler(self):
        bridge=self
        class Handler(BaseHTTPRequestHandler):
            def log_message(self,*args):
                pass
            def do_POST(self):
                self.close_connection=True
                if self.path != '/v1/chat/completions':
                    self.reply(404,{'error':{'message':'unsupported local API path'}});return
                try:
                    if len(self.headers.get_all('Content-Length',[]))!=1 or len(self.headers.get_all('Content-Type',[]))!=1 or self.headers.get('Transfer-Encoding') or self.headers.get('Content-Type','').split(';')[0] != 'application/json':
                        raise ValueError('JSON content length required')
                    length=int(self.headers.get('Content-Length','0'))
                    if not 0 < length <= 65536:
                        raise ValueError('bounded request required')
                    self.connection.settimeout(5)
                    raw=self.rfile.read(length)
                    if len(raw)!=length:
                        raise ValueError('incomplete request')
                    result=bridge.complete(strict_json(raw))
                except (ValueError,TypeError,KeyError):
                    self.reply(400,{'error':{'message':'request outside controller bridge contract'}});return
                except (RuntimeError,OSError):
                    self.reply(502,{'error':{'message':'controller model unavailable; stop attempt'}});return
                self.reply(200,result)
            def reply(self,status,body):
                raw=json.dumps(body,separators=(',',':')).encode()
                self.send_response(status);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(raw)));self.end_headers();self.wfile.write(raw)
        return Handler

    def server(self):
        server=BoundedHTTPServer(('127.0.0.1',0),self.handler())
        server.daemon_threads=True
        return server
