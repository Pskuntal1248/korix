# Reviewed execution candidate. Requires separate explicit owner approval before use.
# One authored Stratus wiring smoke test, not a blind diagnosis benchmark.
import datetime,hashlib,json,os,pathlib,re,signal,socket,subprocess,sys,tempfile,time,urllib.request,urllib.error
root=pathlib.Path.cwd()
if sys.argv[1:]!=['--approved-once']:raise SystemExit('STOP: separate explicit approval and --approved-once required')
anchor='711f5b77ce8fbedcd45017d89d3e4c00c468070b'
subprocess.run(['git','merge-base','--is-ancestor',anchor,'HEAD'],check=True)
source_hashes={'agents/korix_adapter/supervisor.py': '3ed5d0a21ee8996d858d9fcf25b2e392dda9a0f3afff9a4f8ac583ed9077c0a4', 'agents/test_supervisor_identity.py': 'bba9dda04795ba5ae0c94452c4cf73ccb0b76f40ea6b366b2cd432118632a83f', 'cmd/korix/stateless_attempt_regression_test.go': 'f9157b298b0252a25c6893e6f6cae4cead2bcf17aa907cbf1b493e1457250ebe', 'cmd/korix/stateless_attempt_test.go': '4e8193c15e3db7cf265be22fec42d8b721a7fc1ef383e2d97ce8eb9cd23aa2ff', 'cmd/korix/stateless_experiment_test.go': 'cc9772a75eb2490a3f61a089193bbd231465f4e13e4e6f3c125c3798258f35e6', 'docs/native-clients-operator-test.md': '20382bc378a540e2fca60743e61c12ea2b61f94c19d8854824e40bb75a79044c', 'internal/admission/admission.go': 'a28587c2b3fe330513957bf48981ea8843a26cbfc8f25bea99a7efbbbb23c27f'}
source_hashes.update({'internal/llmbroker/broker.go': '1fe8c4938d50b76ce9025354148d2211f76bb329a879978a0695da5572d35c48', 'internal/llmbroker/provider_failure.go': 'd04839277d0607a63e3264429feffae5c43b9ea2ffbb7dab998b4acd9addcb19', 'internal/llmbroker/provider_failure_test.go': 'd7f6b8be03acf99660bb4a941ce105ca2de50b53e99b154d6c20781a29c108c6'})
for name,digest in source_hashes.items():
 if hashlib.sha256((root/name).read_bytes()).hexdigest()!=digest:raise SystemExit('STOP: reviewed source differs: '+name)

# The fixed attempt identity cannot be renewed by moving history or rerunning this launcher.
identity='stratus-haiku-20261031-one'
project='stratus-local-wiring'
profile=root/'test/multiservice/stratus-live-profile.json'
policy=root/'test/multiservice/runtime-policy.json'
if not profile.is_file():raise SystemExit('STOP: prepared profile missing')
artifact_hashes={'test/multiservice/stratus-live-profile.json': '3210b5d94b1f29cb9ec9032087f8be69a34342b2af35bb7d466979c904166c5e', 'test/multiservice/stratus-live-scenario.yaml': 'db627a1799b1d5579b05501dfee636cc95ed1d2b893d1d3f5e372006e822ff40', 'test/multiservice/stratus-live-catalog.json': '6f4ecbc66ce91f12df65c7225159c66b0592b5ea0a6a5ab310769498c778dd48', 'test/multiservice/runtime-policy.json': '0a0445a18badd5296c3a263f18856c313af49449631504f54c4523dcd8517703'}
for name,digest in artifact_hashes.items():
 if hashlib.sha256((root/name).read_bytes()).hexdigest()!=digest:raise SystemExit('STOP: prepared artifact changed: '+name)

profile_data=json.loads(profile.read_text())
if profile_data['agent']['maxSteps']!=20 or profile_data['limits']['agent']!='240s':raise SystemExit('STOP: profile limits changed')
context=root/'test/multiservice/stratus-e2e-agent'
if hashlib.sha256((context/'manifest.json').read_bytes()).hexdigest()!='3375dedbaa61f220e182d9ffeaabe059ed8d2b12e4a44df97fa49a13b9132610':raise SystemExit('STOP: prepared manifest changed')
manifest=json.loads((context/'manifest.json').read_text())
if manifest.get('base')!='python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487' or manifest.get('graph_service')!='api' or manifest.get('running_retry_attempts')!=1 or not manifest.get('actual_driver_orchestration'):raise SystemExit('STOP: prepared context policy changed')
for name,digest in manifest['files'].items():
 path=context/name
 if pathlib.Path(name).is_absolute() or '..' in pathlib.Path(name).parts or path.is_symlink() or hashlib.sha256(path.read_bytes()).hexdigest()!=digest:raise SystemExit('STOP: prepared context file changed')
# The engine builds from this checked context; this tag is only a preflight build-cache check.
if subprocess.run(['docker','image','inspect','korix-stratus-e2e:local'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL).returncode:raise SystemExit('STOP: prepared Docker image missing')
# Literal env-file parsing only. Never source/eval a file or print a credential.
keysource=root/'.env'
if keysource.is_symlink() or keysource.stat().st_size>1048576:raise SystemExit('STOP: unsafe key source')
values=[]
for line in keysource.read_text().splitlines():
 line=line.strip()
 if line.startswith('export '):line=line[7:].strip()
 k,sep,v=line.partition('=')
 if k.strip()!='OPENROUTER_API_KEY':continue
 if not sep:raise SystemExit('STOP: invalid key assignment')
 v=v.strip()
 if len(v)>=2 and v[0] in ['"',"'"]:
  if v[-1]!=v[0]:raise SystemExit('STOP: invalid quoted key')
  v=v[1:-1]
 if not v or any(c.isspace() or c in '$`\\"\'\0' for c in v):raise SystemExit('STOP: key must be a literal value')
 values.append(v)
if len(values)!=1:raise SystemExit('STOP: exactly one OPENROUTER_API_KEY in repo .env required')
# Keep one durable local launcher claim outside the project, never auto-delete it.
claimroot=pathlib.Path.home()/'.config/korix/launcher-claims'
for parent in [claimroot,*claimroot.parents]:
 if parent.is_symlink():raise SystemExit('STOP: unsafe claim directory')
claimroot.mkdir(parents=True,exist_ok=True,mode=0o700)
os.chmod(claimroot,0o700)
claim=claimroot/(identity+'.json')
try:fd=os.open(claim,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
except FileExistsError:raise SystemExit('STOP: this one-attempt launcher was already used; do not retry')
with os.fdopen(fd,'w') as f:json.dump({'identity':identity,'created_at':datetime.datetime.now(datetime.timezone.utc).isoformat()},f)
out=pathlib.Path(tempfile.mkdtemp(prefix='korix-stratus-once-'));os.chmod(out,0o700)
keyfile=out/'model.env'
fd=os.open(keyfile,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
with os.fdopen(fd,'w') as f:f.write('OPENROUTER_API_KEY='+values[0]+'\n')
values.clear()
print('Private run directory:',out,flush=True)
binary=out/'korix'
subprocess.run(['go','build','-o',str(binary),'./cmd/korix'],check=True)
digest=subprocess.check_output([str(binary),'onboard','--project',str(root),'--runtime-policy',str(policy),'--profile-digest',str(profile)],text=True).strip()
if not re.fullmatch('[a-f0-9]{64}',digest):raise SystemExit('STOP: invalid profile digest')
grant={'scope':'operator-run','owner':project,'id':identity,'project_id':project,'profile_sha256':digest,'expires_at':(datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(hours=1)).isoformat(),'env_file':str(keyfile),'model':'anthropic/claude-haiku-5.5','provider':'anthropic','native_envelope':'full-client','product_profile':'sregym-stratus','model_context_tokens':1000000,'model_max_output_tokens':128000,'max_steps':20,'max_seconds':240,'max_calls':20,'max_tokens':1024,'max_total_tokens':60000,'input_usd_per_million':0.1,'output_usd_per_million':0.5,'max_run_usd':0.05}
config=out/'serve-config.json';config.write_text(json.dumps({'projects':[{'id':project,'name':'Authored Stratus wiring smoke test','project':str(root),'runtime_policy':str(policy),'model_approval':grant}]}));os.chmod(config,0o600)
# Choose a currently free loopback port; bind failure later is a stop, never kill another service.
with socket.socket() as s:s.bind(('127.0.0.1',0));port=s.getsockname()[1]
base='http://127.0.0.1:'+str(port);token=out/'api-token';history=out/'history';log=(out/'serve.log').open('w')
env=dict(os.environ);env.pop('OPENROUTER_API_KEY',None)
server=subprocess.Popen([str(binary),'serve','--config',str(config),'--history',str(history),'--token-file',str(token),'--listen','127.0.0.1:'+str(port)],stdout=log,stderr=log,env=env)
leave=False;active=False
class Unknown(Exception):pass
def request(method,path,body=None,key=None):
 headers={'Authorization':'Bearer '+token.read_text().strip(),'Content-Type':'application/json'}
 if key:headers['Idempotency-Key']=key
 data=json.dumps(body).encode() if body is not None else None
 try:
  with urllib.request.urlopen(urllib.request.Request(base+path,data=data,headers=headers,method=method),timeout=15) as response:return response.status,json.load(response)
 except urllib.error.HTTPError as e:
  try:return e.code,json.load(e)
  except Exception:return e.code,{}
 except (OSError,ValueError):raise Unknown('transport or response unknown') from None
try:
 for unused in range(100):
  if server.poll() is not None:raise SystemExit('STOP: service exited; private log retained')
  if token.exists():
   try:
    if request('GET','/v1/experiments')[0]==200:break
   except Unknown:pass
  time.sleep(.1)
 else:raise SystemExit('STOP: local service not ready')
 status,registration=request('POST','/v1/onboarding',{'project_id':project,'profile_yaml':profile.read_text()},identity+'-onboard')
 if status!=201:raise SystemExit('STOP: onboarding rejected HTTP '+str(status)+'; no run submitted')
 if not isinstance(registration,dict) or not isinstance(registration.get('experiment'),dict):raise SystemExit('STOP: registration response invalid; no run submitted')
 experiment=registration['experiment'].get('id')
 if not isinstance(experiment,str) or not experiment.startswith('owned-'):raise SystemExit('STOP: missing registered experiment')
 # From this point any interrupted/unknown submission may have executed. Never resubmit.
 active=True
 status,record=request('POST','/v1/runs',{'experiment_id':experiment},identity+'-run')
 rid=record.get('run_id') if isinstance(record,dict) else None
 if status>=500 or status==202 and (not isinstance(rid,str) or not re.fullmatch('run-[a-zA-Z0-9-]+',rid)):raise Unknown('submission acknowledgement ambiguous')
 if status!=202:
  if status not in [400,401,403,404,409,422]:raise Unknown('submission status ambiguous')
  active=False;raise SystemExit('STOP: run rejected HTTP '+str(status)+'; no retry')
 (out/'run-id').write_text(rid);print('Run:',rid,flush=True)
 terminal={'passed','failed','unscored','cancelled','interrupted'};last=None;deadline=time.monotonic()+900
 while time.monotonic()<deadline:
  status,record=request('GET','/v1/runs/'+rid)
  if status!=200:raise Unknown('run state unavailable')
  if not isinstance(record,dict):raise Unknown('run record invalid')
  state=record.get('state')
  if state!=last:print('State:',state,flush=True);last=state
  if state in terminal:
   if record.get('cleanup')!='complete':raise Unknown('terminal run cleanup not confirmed')
   active=False;break
  if state not in {'accepted','running','cancelling'}:raise Unknown('unknown run state')
  time.sleep(2)
 else:
  request('POST','/v1/runs/'+rid+'/cancel')
  raise Unknown('deadline reached; cancellation requested, cleanup unconfirmed')
 print('Terminal:',record.get('state'),'cleanup:',record.get('cleanup'),'missing_evidence:',record.get('missing_evidence'),flush=True)
 for suffix in ['result','export']:
  status,data=request('GET','/v1/runs/'+rid+'/'+suffix)
  if status==200:(out/(suffix+'.json')).write_text(json.dumps(data,indent=2))
  else:print(suffix,'unavailable HTTP',status)
 audit=history/rid/'gateway-audit.log'
 if audit.exists():
  audit_text=audit.read_text()
  print('Provider diagnostic:',json.dumps({'http_status':re.findall(r'llmbroker: provider returned status ([0-9]{3})',audit_text),'classification':re.findall(r'class=([a-z_]{1,64}); billing=unknown',audit_text)}),flush=True)
 usage=history/rid/'model-usage.json'
 if usage.exists():
  u=json.loads(usage.read_text())
  print('Usage:',json.dumps({k:u.get(k) for k in ['calls','provider_reported_usd','cost_complete','input_tokens','output_tokens','total_tokens','token_measured_calls','tokens_complete']}),flush=True)
 print('Evidence saved locally:',out,flush=True)
except (Unknown,KeyboardInterrupt):
 leave=active
 print('UNKNOWN or interrupted. Do not rerun. Inspect private history in',out,flush=True)
 if active:print('Local server left running; PID',server.pid,'port',port,flush=True)
 raise SystemExit(2)
finally:
 if active:leave=True;print('Active run or unknown submission: service preserved, PID',server.pid,'private directory',out,flush=True)
 if not leave:
  server.terminate()
  try:server.wait(timeout=95)
  except subprocess.TimeoutExpired:print('STOP: graceful shutdown unconfirmed; service not force-killed',flush=True)
 log.close()
