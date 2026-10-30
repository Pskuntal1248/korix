"""Run ONLY inside a fresh network namespace. Official executable not redistributed.

The outer entrypoint verifies the pinned official binary, mounts a clean root,
with no provider credentials or external network, and executes a local MCP/SSE
runtime double. This is not a model repair or billed-provider acceptance test.
"""
import sys
if '--inside' not in sys.argv:
 import argparse,hashlib,pathlib,subprocess,shutil
 parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--binary',required=True);a=parser.parse_args()
 binary=pathlib.Path(a.binary).absolute()
 if binary.is_symlink() or not binary.is_file() or hashlib.sha256(binary.read_bytes()).hexdigest()!='4487042b4c4f5d88d4568f68ae98aae0b1ffae58864cf57fb868641bc5f84594':raise SystemExit('Exact unmodified official Linux x64 Claude Code2.1.314 required')
 bwrap=shutil.which('bwrap')
 if not bwrap:raise SystemExit('Network isolation unavailable, no client started')
 here=pathlib.Path(__file__).absolute();modules=here.parent.parent
 command=[bwrap,'--unshare-all','--die-with-parent','--new-session','--ro-bind','/usr','/usr','--ro-bind','/bin','/bin','--ro-bind','/lib','/lib','--ro-bind','/lib64','/lib64','--proc','/proc','--dev','/dev','--tmpfs','/tmp','--dir','/app','--ro-bind',str(binary),'/app/claude','--ro-bind',str(here),'/app/verify.py','--ro-bind',str(modules),'/app/modules','--clearenv','--setenv','PATH','/usr/bin:/bin','/usr/bin/python3','/app/verify.py','--inside']
 raise SystemExit(subprocess.run(command,timeout=35).returncode)
# With --inside this code still refuses a host namespace by checking for any
# non-loopback interface and any default route before starting the executable.
import pathlib,hashlib
if hashlib.sha256(pathlib.Path('/app/claude').read_bytes()).hexdigest()!='4487042b4c4f5d88d4568f68ae98aae0b1ffae58864cf57fb868641bc5f84594':raise SystemExit('Pinned binary required')
if {line.split(':')[0].strip() for line in pathlib.Path('/proc/net/dev').read_text().splitlines()[2:]}-{'lo'}:raise SystemExit('Nonloopback interface, client refused')
if pathlib.Path('/proc/net/route').exists() and len(pathlib.Path('/proc/net/route').read_text().splitlines())>1:raise SystemExit('Network route, client refused')
import http.server,json,threading,subprocess,os,pathlib
requests=[];controller_calls=[]
import socket
if not os.environ.get('KORIX_LOCAL_REAL_CONTROLLER'):
 controller=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);controller.bind('/tmp/controller.sock');os.chmod('/tmp/controller.sock',0o600);controller.listen()
def accept():
 c,_=controller.accept()
 with c,c.makefile('r') as r,c.makefile('w') as w:
  for line in r:
   action=json.loads(line);controller_calls.append(action);w.write(json.dumps({'ok':True,'output':'accepted; independent grade not asserted'})+'\n');w.flush()
if not os.environ.get('KORIX_LOCAL_REAL_CONTROLLER'):threading.Thread(target=accept,daemon=True).start()
class Handler(http.server.BaseHTTPRequestHandler):
 def log_message(self,*a):pass
 def do_POST(self):
  body=self.rfile.read(int(self.headers.get('Content-Length','0')));j=json.loads(body);requests.append({'path':self.path,'body':j})
  if self.path.startswith('/v1/messages/count_tokens'):
   data=b'{"input_tokens":100}';self.send_response(200);self.send_header('Content-Type','application/json');self.end_headers();self.wfile.write(data);return
  self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers()
  events=[('message_start',{'type':'message_start','message':{'id':'msg_local_scripted','type':'message','role':'assistant','model':j['model'],'content':[],'stop_reason':None,'stop_sequence':None,'usage':{'input_tokens':100,'output_tokens':0}}}),('content_block_start',{'type':'content_block_start','index':0,'content_block':{'type':'text','text':''}}),('content_block_delta',{'type':'content_block_delta','index':0,'delta':{'type':'text_delta','text':'LOCAL SCRIPTED RESPONSE ONLY'}}),('content_block_stop',{'type':'content_block_stop','index':0}),('message_delta',{'type':'message_delta','delta':{'stop_reason':'end_turn','stop_sequence':None},'usage':{'output_tokens':6}}),('message_stop',{'type':'message_stop'})]
  if not controller_calls:
   assert any(t['name']=='mcp__korix__submit' for t in j['tools'])
   events[1]=('content_block_start',{'type':'content_block_start','index':0,'content_block':{'type':'tool_use','id':'tool_local_submit','name':'mcp__korix__submit','input':{}}})
   events[2]=('content_block_delta',{'type':'content_block_delta','index':0,'delta':{'type':'input_json_delta','partial_json':'{}'}})
   events[-2][1]['delta']['stop_reason']='tool_use'
  for typ,data in events:self.wfile.write(('event: '+typ+'\ndata: '+json.dumps(data)+'\n\n').encode())
server=http.server.HTTPServer(('127.0.0.1',0),Handler);threading.Thread(target=server.serve_forever,daemon=True).start()
os.makedirs('/tmp/home',exist_ok=True);os.makedirs('/tmp/run',exist_ok=True)
env={'HOME':'/tmp/home','PATH':'/usr/bin:/bin','ANTHROPIC_BASE_URL':os.environ.get('KORIX_LOCAL_ACCOUNTING_GATEWAY',f'http://127.0.0.1:{server.server_port}'),'ANTHROPIC_AUTH_TOKEN':os.environ.get('KORIX_LOCAL_ACCOUNTING_BEARER','local-placeholder-not-real-credential'),'ANTHROPIC_API_KEY':'','CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC':'1','DISABLE_TELEMETRY':'1','DISABLE_ERROR_REPORTING':'1','DISABLE_AUTOUPDATER':'1','CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY':'1'}
tools=[{'name':'submit','description':'Submit to independent grading, not a success verdict','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}]
if os.environ.get('KORIX_LOCAL_REPAIR_SIM')=='1':tools.insert(0,{'name':'set_env','description':'Change permitted visible app environment key','inputSchema':{'type':'object','properties':{'key':{'type':'string'},'value':{'type':'string'}},'required':['key','value'],'additionalProperties':False}})
pathlib.Path('/tmp/run/tools.json').write_text(json.dumps(tools))
mcp={'mcpServers':{'korix':{'type':'stdio','command':'/usr/bin/python3','args':['-m','korix_adapter','--socket','/tmp/controller.sock','--catalog','/tmp/run/tools.json'],'env':{'PYTHONPATH':'/app/modules'}}}}
pathlib.Path('/tmp/run/mcp.json').write_text(json.dumps(mcp))
p=subprocess.run(['/app/claude','-p','Reply using the provided local response.','--output-format','stream-json','--verbose','--no-session-persistence','--setting-sources','','--strict-mcp-config','--mcp-config','/tmp/run/mcp.json','--tools','','--allowedTools',','.join('mcp__korix__'+t['name'] for t in tools),'--disable-slash-commands','--model',os.environ.get('KORIX_LOCAL_ACCOUNTING_MODEL','claude-sonnet-4'),'--max-turns','3'],env=env,cwd='/tmp/run',capture_output=True,text=True,timeout=25)
assert not p.stderr,p.stderr
output=[json.loads(line) for line in p.stdout.splitlines() if line.strip()]
init=next(row for row in output if row.get('subtype')=='init')
assert set(init['tools'])=={'mcp__korix__'+t['name'] for t in tools} and init['analytics_disabled'] is True
assert init['claude_code_version']=='2.1.314'
if os.environ.get('KORIX_LOCAL_EXPECT_REFUSAL')=='1':
 assert p.returncode!=0 and controller_calls==[],(p.returncode,controller_calls)
 print(json.dumps({'runtime':'official Claude Code2.1.314','expected_refusal':True,'controller_calls':controller_calls,'paid_inference':False}))
 raise SystemExit(0)
print(json.dumps({'runtime':'official Claude Code2.1.314','network':'isolated loopback only','provider':'scripted SSE, no real inference','local_requests':len(requests),'controller_calls':controller_calls,'grade_verified':False,'paid_accounting_verified':False}))
assert p.returncode==0 and 'LOCAL SCRIPTED RESPONSE ONLY' in p.stdout
assert os.environ.get('KORIX_LOCAL_ACCOUNTING_GATEWAY') or (requests and all(r['path'].startswith('/v1/messages') for r in requests))

assert os.environ.get('KORIX_LOCAL_REAL_CONTROLLER') or controller_calls==[{'tool':'submit','args':{}}],controller_calls
assert 'mcp__korix__submit' in p.stdout and 'permission_denials":[]' in p.stdout
