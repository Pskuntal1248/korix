"""Raw native Messages bridge to fixed controller financial route, not a facade."""
import json,secrets
from http.server import BaseHTTPRequestHandler
from .chat_bridge import BoundedHTTPServer
from .control import controller
class AnthropicPassthrough:
 def __init__(self,socket,model,beta,query,version):
  if not model.startswith('anthropic/claude-') or version!='2023-06-01' or any(c in beta+query+version for c in '\r\n'):raise ValueError('fixed native route policy required')
  self.socket=socket;self.model=model;self.beta=beta;self.query=query;self.version=version;self.bearer=secrets.token_urlsafe(32)
 def server(self):
  bridge=self
  class Handler(BaseHTTPRequestHandler):
   def log_message(self,*args):pass
   def do_POST(self):
    self.close_connection=True
    path='/v1/messages'+('?' + bridge.query if bridge.query else '')
    if self.path!=path:self.send_error(404);return
    if self.headers.get('Authorization')!='Bearer '+bridge.bearer:self.send_error(401);return
    try:
     if any(len(self.headers.get_all(h,[]))!=1 for h in ['Content-Length','Content-Type','Authorization']) or len(self.headers.get_all('Anthropic-Beta',[]))>1 or len(self.headers.get_all('Anthropic-Version',[]))>1 or self.headers.get('Transfer-Encoding') or self.headers.get('Content-Encoding') or self.headers.get('Content-Type','').split(';')[0]!='application/json' or self.headers.get('Anthropic-Beta','')!=bridge.beta or self.headers.get('Anthropic-Version','')!=bridge.version:raise ValueError('exact native headers required')
     size=int(self.headers['Content-Length'])
     if not 0<size<=100000:raise ValueError('bounded raw body')
     self.connection.settimeout(30);raw=self.rfile.read(size)
     if len(raw)!=size:raise ValueError('complete body')
     envelope=json.dumps({'body':raw.decode('utf-8'),'raw_query':bridge.query,'beta':bridge.beta,'version':bridge.version},separators=(',',':'))
     if len(envelope.encode())>131072:raise ValueError('controller wire bound')
     with controller(bridge.socket) as channel:result=channel.call('llm',{'anthropic':envelope})
     if not result.get('ok') or not isinstance(result.get('output'),str):raise RuntimeError('settlement refused')
     output=result['output'].encode()
     if not output or len(output)>128<<10:raise RuntimeError('complete native output required')
    except (ValueError,RuntimeError,OSError,UnicodeError):self.send_error(400,'Native route refused or outcome unknown');return
    self.send_response(200);self.send_header('Content-Type','text/event-stream');self.send_header('Content-Length',str(len(output)));self.send_header('Cache-Control','no-store');self.end_headers();self.wfile.write(output)
  return BoundedHTTPServer(('127.0.0.1',0),Handler)
