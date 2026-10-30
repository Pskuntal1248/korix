"""Pinned Copilot1.0.105 offline BYOK/MCP probe, fake provider only.
No login, subscription, real inference, Docker or production bridge claim.
"""
import os,sys,json,tempfile,subprocess,threading,hashlib
from pathlib import Path
from http.server import HTTPServer,BaseHTTPRequestHandler
ROOT=Path(__file__).resolve().parents[1]
sys.path.insert(0,str(ROOT))
BINARY=os.environ.get('KORIX_COPILOT_BINARY','')
if not os.path.isabs(BINARY) or Path(BINARY).is_symlink() or hashlib.sha256(Path(BINARY).read_bytes()).hexdigest()!='3bd8bdc75670d7b4ec445725f6a5b9af66ee7ec49e6194646e4a40a0bc09091c':raise ValueError('exact reviewed Copilot1.0.105 binary required')
repair=os.environ.get('KORIX_TEST_COPILOT_REPAIR')=='1'
external=os.environ.get('KORIX_TEST_REAL_CONTROLLER')=='1'
from korix_adapter.supervisor import Supervisor
from korix_adapter.channel import Channel
calls=[];requests=[]
class C:
 def call(self,t,a):calls.append((t,a));return {'ok':True,'output':'submission accepted for independent grading'}
with tempfile.TemporaryDirectory() as work:
 catalog=Path(work)/'tools.json';catalog.write_text(json.dumps([{'name':'submit','description':'Submit for independent grading','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]))
 if repair:
  tools=json.loads(catalog.read_text());tools.insert(0,{'name':'set_env','description':'Change scoped app config','inputSchema':{'type':'object','properties':{'key':{'type':'string'},'value':{'type':'string'}},'required':['key','value'],'additionalProperties':False}});catalog.write_text(json.dumps(tools))
 sup=Supervisor(Channel(sys.stdin,sys.stdout) if external else C(),work);threading.Thread(target=sup.serve,daemon=True).start()
 class H(BaseHTTPRequestHandler):
  def log_message(self,*a):pass
  def do_GET(self):self.send_response(404);self.end_headers()
  def do_POST(self):
   body=json.loads(self.rfile.read(int(self.headers['Content-Length'])));requests.append({'path':self.path,'body':body})
   names=[t.get('function',{}).get('name') for t in body.get('tools',[])];target=next((n for n in names if n and n.endswith('submit')),None)
   count=sum(m.get('role')=='tool' for m in body.get('messages',[]));done=count>=(2 if repair else 1)
   if repair and count==0:target=next(n for n in names if n and n.endswith('set_env'))
   if target and not done:delta={'tool_calls':[{'index':0,'id':'call_'+str(count),'type':'function','function':{'name':target,'arguments':json.dumps({'key':'APP_MODE','value':'ok'}) if target.endswith('set_env') else '{}'}}]};finish='tool_calls'
   else:delta={'content':'local fake complete'};finish='stop'
   self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers()
   for d,f in [(delta,None),({},finish)]:self.wfile.write(('data: '+json.dumps({'id':'probe','object':'chat.completion.chunk','created':1,'model':'korix-controller','choices':[{'index':0,'delta':d,'finish_reason':f}]})+'\n\n').encode())
   self.wfile.write(b'data: [DONE]\n\n');self.wfile.flush()
 server=HTTPServer(('127.0.0.1',0),H);threading.Thread(target=server.serve_forever,daemon=True).start()
 home=Path(work)/'home';home.mkdir();mcp={'mcpServers':{'korix':{'type':'stdio','command':'/usr/bin/python3','args':['-m','korix_adapter','--socket',sup.path,'--catalog',str(catalog)],'env':{'PYTHONPATH':str(ROOT)},'tools':['*']}}}
 env={'PATH':'/usr/bin:/bin','HOME':str(home),'COPILOT_HOME':str(home),'TMPDIR':str(home),'COPILOT_OFFLINE':'true','COPILOT_PROVIDER_BASE_URL':f'http://127.0.0.1:{server.server_port}/v1','COPILOT_PROVIDER_TYPE':'openai','COPILOT_PROVIDER_WIRE_API':'completions','COPILOT_PROVIDER_MODEL_ID':'gpt-4.1','COPILOT_PROVIDER_WIRE_MODEL':'korix-controller','COPILOT_PROVIDER_MAX_PROMPT_TOKENS':'32768','COPILOT_PROVIDER_MAX_OUTPUT_TOKENS':'1024','NO_COLOR':'1','USE_TGREP':'false'}
 version=subprocess.run([BINARY,'--version'],env={'PATH':'/usr/bin:/bin','HOME':str(home),'TMPDIR':str(home)},capture_output=True,text=True,check=True,timeout=5).stdout.splitlines()[0]
 if version!='GitHub Copilot CLI 1.0.105.':raise ValueError('exact version required')
 args=[BINARY,'--no-auto-update','--disable-client-telemetry','--no-custom-instructions','--disable-builtin-mcps','--no-ask-user','--no-experimental','--no-bash-env','--disallow-temp-dir','--sync-session=off','--additional-mcp-config',json.dumps(mcp),'--available-tools='+','.join('korix-'+t['name'] for t in json.loads(catalog.read_text())),'--allow-tool=korix(submit)',*(['--allow-tool=korix(set_env)'] if repair else []),'--output-format','json','--model','gpt-4.1','-p','Use the supplied submit tool once.']
 try:r=subprocess.run(args,env=env,cwd=home,stdin=subprocess.DEVNULL,capture_output=True,text=True,timeout=20);result={'returncode':r.returncode,'stdout':r.stdout,'stderr':r.stderr}
 except subprocess.TimeoutExpired as e:result={'timeout':True,'stdout':str(e.stdout),'stderr':str(e.stderr)}
 sup.close();server.shutdown()
 assert result.get('returncode')==0,result
 assert len(requests)==(3 if repair else 2),len(requests)
 assert all(q['path']=='/v1/chat/completions' for q in requests)
 expected=[('set_env',{'key':'APP_MODE','value':'ok'}),('submit',{})] if repair else [('submit',{})]
 if not external:assert calls==expected,calls
 assert '"success":true' in result['stdout'],result
 evidence={'client':'Copilot1.0.105','requests':len(requests),'controller_calls':len(expected),'status':'passed','scope':'actual CLI/offline local fake Chat SSE/MCP/supervisor/'+('actual gateway/shared ledger' if external else 'fake controller')+'; no broker/Docker/model acceptance','request_shapes':[{'fields':list(q['body']),'tool_names':[t['function']['name'] for t in q['body'].get('tools',[])],'message_shapes':[{'role':m['role'],'fields':list(m)} for m in q['body']['messages']]} for q in requests]}
 print(json.dumps(evidence,indent=2),file=sys.stderr if external else sys.stdout)
