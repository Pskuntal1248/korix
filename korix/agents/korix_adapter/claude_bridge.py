"""Strict documented Messages facade for scoped Claude wrapper preparation.

Protocol groundwork only, not observed Claude Code request compatibility.
No vendor client execution, account or provider disclosure. Explicit controller
model/generation bounds differ from native Anthropic behavior. Unsupported
thinking/server tools/helpers/parallel output fail before inference.
"""
import json
from http.server import BaseHTTPRequestHandler
from .chat_bridge import ChatBridge,BoundedHTTPServer,strict_json

class ClaudeBridge:
 def __init__(self,socket,catalog,cap):
  if type(cap) is not int or not 1<=cap<=65536:raise ValueError('explicit controller reply cap required')
  self.native=ChatBridge(socket,catalog,full_client=True);self.catalog=catalog;self.cap=cap
  self.aliases={'mcp__korix__'+t['name']:t['name'] for t in catalog}
 def text(self,value):
  if isinstance(value,str):return value
  if not isinstance(value,list) or not value:raise ValueError('complete text blocks required')
  for block in value:
   if not isinstance(block,dict) or set(block)-{'type','text','cache_control'} or block.get('type')!='text' or not isinstance(block.get('text'),str):raise ValueError('only complete text context supported')
   if 'cache_control' in block and block['cache_control']!={'type':'ephemeral'}:raise ValueError('unsupported cache metadata')
  # Keep original blocks including exact text/cache metadata labelled as data.
  return json.dumps({'original_text_blocks':value},separators=(',',':'))
 def complete(self,request):
  fields={'model','max_tokens','system','messages','tools','stream','tool_choice'}
  if not isinstance(request,dict) or set(request)!=fields or request['model']!='korix-controller' or type(request['max_tokens']) is not int or request['max_tokens']!=self.cap or request['stream'] is not True or request['tool_choice']!={'type':'auto','disable_parallel_tool_use':True}:raise ValueError('exact documented Messages/controller-generation shape required')
  expected=[{'name':'mcp__korix__'+t['name'],'description':t['description'],'input_schema':t['inputSchema']} for t in self.catalog]
  encode=lambda v:json.dumps(v,sort_keys=True,separators=(',',':'))
  if not isinstance(request['tools'],list) or len(request['tools'])!=len(expected) or sorted(map(encode,request['tools']))!=sorted(map(encode,expected)):raise ValueError('only complete fixed scoped MCP schemas required')
  messages=request['messages']
  if not isinstance(messages,list) or not 1<=len(messages)<=31 or not isinstance(messages[0],dict) or set(messages[0])!={'role','content'} or messages[0]['role']!='user':raise ValueError('full initial task required')
  native=[{'role':'user','content':json.dumps({'client_context':self.text(request['system']),'task':self.text(messages[0]['content'])},separators=(',',':'))}]
  pending=None
  for message in messages[1:]:
   if not isinstance(message,dict) or set(message)!={'role','content'} or not isinstance(message['content'],list) or not message['content']:raise ValueError('complete paired native history required')
   blocks=message['content']
   if message['role']=='assistant' and pending is None:
    calls=[b for b in blocks if isinstance(b,dict) and b.get('type')=='tool_use']
    texts=[b for b in blocks if isinstance(b,dict) and b.get('type')=='text']
    if len(calls)!=1 or len(calls)+len(texts)!=len(blocks):raise ValueError('one complete tool call with optional text only')
    call=calls[0]
    if set(call)!={'type','id','name','input'} or call['name'] not in self.aliases or not isinstance(call['input'],dict) or not isinstance(call['id'],str) or not 1<=len(call['id'])<=128:raise ValueError('exact scoped call required')
    for block in texts:
     if set(block)!={'type','text'} or not isinstance(block['text'],str):raise ValueError('complete assistant text required')
    pending=call['id'];native.append({'role':'assistant','content':json.dumps({'original_text_blocks':texts},separators=(',',':')) if texts else '', 'tool_calls':[{'id':pending,'type':'function','function':{'name':self.aliases[call['name']],'arguments':json.dumps(call['input'],separators=(',',':'))}}]})
   elif message['role']=='user' and pending is not None:
    if len(blocks)!=1 or not isinstance(blocks[0],dict):raise ValueError('one paired tool result required')
    result=blocks[0]
    if set(result)-{'type','tool_use_id','content','is_error'} or result.get('type')!='tool_result' or result.get('tool_use_id')!=pending or type(result.get('is_error',False)) is not bool:raise ValueError('matching complete tool output required')
    content=self.text(result.get('content'))
    native.append({'role':'tool','tool_call_id':pending,'content':json.dumps({'is_error':result.get('is_error',False),'content':content},separators=(',',':'))});pending=None
   else:raise ValueError('unsupported context mutation or unpaired result')
  if pending is not None:raise ValueError('unfinished client tool call')
  result=self.native.complete({'model':'korix-controller','messages':native,'tools':[{'type':'function','function':{'name':t['name'],'description':t['description'],'parameters':t['inputSchema']}} for t in self.catalog]})
  call=result['choices'][0]['message']['tool_calls'][0];name=call.get('function',{}).get('name')
  if name not in self.aliases.values():raise RuntimeError('unknown controller tool')
  args=strict_json(call['function']['arguments'])
  if not isinstance(args,dict):raise RuntimeError('controller object arguments required')
  return {'id':result['id'],'type':'message','role':'assistant','model':'korix-controller','content':[{'type':'tool_use','id':call['id'],'name':'mcp__korix__'+name,'input':args}],'stop_reason':'tool_use','stop_sequence':None}
 def handler(self):
  bridge=self
  class Handler(BaseHTTPRequestHandler):
   def log_message(self,*args):pass
   def do_POST(self):
    self.close_connection=True
    if self.path!='/v1/messages':self.send_error(404);return
    try:
     if len(self.headers.get_all('Content-Length',[]))!=1 or len(self.headers.get_all('Content-Type',[]))!=1 or self.headers.get('Transfer-Encoding') or self.headers.get('Content-Type','').split(';')[0]!='application/json':raise ValueError('bounded JSON required')
     length=int(self.headers['Content-Length'])
     if not 0<length<=262144:raise ValueError('request bound')
     self.connection.settimeout(5);raw=self.rfile.read(length)
     if len(raw)!=length:raise ValueError('incomplete body')
     result=bridge.complete(strict_json(raw))
    except (ValueError,KeyError,TypeError):self.send_error(400,'Unsupported scoped Messages contract');return
    except (RuntimeError,OSError):self.send_error(502,'Controller refused; stop');return
    # Full broker accounting completes before any client-visible event. No
    # fabricated usage is added to satisfy vendor SDK counters.
    self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers()
    message=dict(result,content=[],stop_reason=None)
    events=[('message_start',{'type':'message_start','message':message}),('content_block_start',{'type':'content_block_start','index':0,'content_block':dict(result['content'][0],input={})}),('content_block_delta',{'type':'content_block_delta','index':0,'delta':{'type':'input_json_delta','partial_json':json.dumps(result['content'][0]['input'],separators=(',',':'))}}),('content_block_stop',{'type':'content_block_stop','index':0}),('message_delta',{'type':'message_delta','delta':{'stop_reason':'tool_use','stop_sequence':None}}),('message_stop',{'type':'message_stop'})]
    for name,event in events:self.wfile.write(('event: '+name+'\ndata: '+json.dumps(event,separators=(',',':'))+'\n\n').encode())
  return Handler
 def server(self):return BoundedHTTPServer(('127.0.0.1',0),self.handler())
