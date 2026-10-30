"""Exact Gemini0.66.0 local SSE facade, explicit controller-generation mode.

Full system/session/task context is retained. Native model sampling/thinking
hints are validated but not forwarded: controller generation remains final.
No credentials or endpoints can be selected by request input.
"""
import copy,json
from http.server import BaseHTTPRequestHandler
from .chat_bridge import ChatBridge,BoundedHTTPServer,strict_json

WAIT={'type':'boolean','description':'Set to true to wait for all previously requested tools in this turn to complete before starting. Set to false (or omit) to run in parallel. Use true when this tool depends on the output of previous tools.'}
PATH='/v1beta/models/gemini-2.5-flash:streamGenerateContent?alt=sse'

class GeminiBridge:
 def __init__(self,path,catalog):
  self.native=ChatBridge(path,catalog,full_client=True);self.catalog=catalog
  self.aliases={'mcp_korix_'+t['name']:t['name'] for t in catalog}
 def complete(self,r):
  if not isinstance(r,dict) or set(r)!={'contents','systemInstruction','tools','generationConfig'}:raise ValueError('exact Gemini shape required')
  generation={'temperature':1,'topP':.95,'topK':64,'thinkingConfig':{'includeThoughts':True,'thinkingBudget':8192}}
  if strict_json(json.dumps(r['generationConfig']))!=generation or type(r['generationConfig'].get('temperature')) not in (int,float) or type(r['generationConfig'].get('topK')) is not int or type(r['generationConfig'].get('thinkingConfig',{}).get('thinkingBudget')) is not int or r['generationConfig']['thinkingConfig'].get('includeThoughts') is not True:raise ValueError('pinned generation hints required')
  expected=[]
  for t in self.catalog:
   schema=copy.deepcopy(t['inputSchema']);props=schema.setdefault('properties',{})
   if 'wait_for_previous' in props:raise ValueError('sequencing schema collision')
   props['wait_for_previous']=WAIT
   expected.append({'name':'mcp_korix_'+t['name'],'description':t['description'],'parametersJsonSchema':schema})
  if not isinstance(r['tools'],list) or len(r['tools'])!=1 or set(r['tools'][0])!={'functionDeclarations'}:raise ValueError('fixed declarations required')
  incoming=r['tools'][0]['functionDeclarations'];encode=lambda x:json.dumps(x,sort_keys=True,separators=(',',':'))
  if not isinstance(incoming,list) or len(incoming)!=len(expected) or sorted(map(encode,incoming))!=sorted(map(encode,expected)):raise ValueError('exact complete tools required')
  system=r['systemInstruction'];contents=r['contents']
  def text_parts(value,role):
   if not isinstance(value,dict) or set(value)!={'parts','role'} or value['role']!=role or not isinstance(value['parts'],list) or not value['parts']:raise ValueError('complete text message required')
   if any(not isinstance(p,dict) or set(p)!={'text'} or not isinstance(p['text'],str) for p in value['parts']):raise ValueError('only complete text parts supported')
  text_parts(system,'user')
  if not isinstance(contents,list) or not contents or len(contents)>31:raise ValueError('bounded history required')
  text_parts(contents[0],'user')
  initial=json.dumps({'client_system':system,'client_initial':contents[0]},separators=(',',':'))
  if len(initial.encode())>65536:raise ValueError('initial full-client envelope exceeded')
  messages=[{'role':'user','content':initial}];pending=None;seen=set()
  for item in contents[1:]:
   if not isinstance(item,dict) or set(item)!={'role','parts'} or not isinstance(item['parts'],list) or len(item['parts'])!=1:raise ValueError('single complete call/result required')
   part=item['parts'][0]
   if item['role']=='model':
    if pending is not None or not isinstance(part,dict) or set(part)-{'functionCall','thoughtSignature'}:raise ValueError('unsupported model part')
    if 'thoughtSignature' in part and not isinstance(part['thoughtSignature'],str):raise ValueError('invalid signature')
    call=part.get('functionCall')
    if not isinstance(call,dict) or set(call)!={'id','name','args'} or call['name'] not in self.aliases or not isinstance(call['id'],str) or not 1<=len(call['id'])<=128 or call['id'] in seen:raise ValueError('unique scoped function call required')
    args=copy.deepcopy(call['args'])
    if not isinstance(args,dict):raise ValueError('arguments object required')
    if 'wait_for_previous' in args:
     if type(args.pop('wait_for_previous')) is not bool:raise ValueError('boolean sequencing hint required')
    if any(not isinstance(v,str) for v in args.values()):raise ValueError('native string arguments required')
    pending=(call['id'],call['name']);seen.add(call['id'])
    messages.append({'role':'assistant','content':'','tool_calls':[{'id':call['id'],'type':'function','function':{'name':self.aliases[call['name']],'arguments':json.dumps(args,separators=(',',':'))}}]})
   elif item['role']=='user':
    if pending is None or not isinstance(part,dict) or set(part)!={'functionResponse'}:raise ValueError('paired result required')
    result=part['functionResponse']
    if not isinstance(result,dict) or set(result)!={'id','name','response'} or (result['id'],result['name'])!=pending:raise ValueError('result identity mismatch')
    response=result['response']
    if not isinstance(response,dict) or set(response)!={'output'} or not isinstance(response['output'],str):raise ValueError('complete tool output required')
    messages.append({'role':'tool','tool_call_id':pending[0],'content':response['output']});pending=None
   else:raise ValueError('unsupported later role')
  if pending is not None:raise ValueError('missing result')
  result=self.native.complete({'model':'korix-controller','messages':messages,'tools':[{'type':'function','function':{'name':t['name'],'description':t['description'],'parameters':t['inputSchema']}} for t in self.catalog]})
  call=result['choices'][0]['message']['tool_calls'][0];fn=call['function']
  if fn['name'] not in self.aliases.values():raise RuntimeError('unknown controller tool')
  args=strict_json(fn['arguments'])
  return {'candidates':[{'content':{'role':'model','parts':[{'functionCall':{'id':call['id'],'name':'mcp_korix_'+fn['name'],'args':args}}]},'finishReason':'STOP'}]}
 def server(self):
  bridge=self
  class H(BaseHTTPRequestHandler):
   def log_message(self,*a):pass
   def do_POST(self):
    self.close_connection=True
    try:
     if self.path!=PATH:raise ValueError('fixed model path required')
     if len(self.headers.get_all('Content-Length',[]))!=1 or len(self.headers.get_all('Content-Type',[]))!=1 or self.headers.get('Transfer-Encoding') or self.headers.get('Content-Type','').split(';')[0]!='application/json':raise ValueError('bounded JSON required')
     n=int(self.headers['Content-Length'])
     if not 0<n<=262144:raise ValueError('exact request bound exceeded')
     self.connection.settimeout(5);raw=self.rfile.read(n)
     if len(raw)!=n:raise ValueError('incomplete request')
     result=bridge.complete(strict_json(raw));status=200;data=('data: '+json.dumps(result,separators=(',',':'))+'\n\n').encode();kind='text/event-stream'
    except (ValueError,TypeError,KeyError):status=400;data=b'{"error":"outside pinned Gemini contract"}';kind='application/json'
    except (RuntimeError,OSError):status=502;data=b'{"error":"controller unavailable; stop attempt"}';kind='application/json'
    self.send_response(status);self.send_header('Content-Type',kind);self.send_header('Content-Length',str(len(data)));self.end_headers();self.wfile.write(data)
  return BoundedHTTPServer(('127.0.0.1',0),H)
