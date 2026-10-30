"""Prepare an unmodified Claude Code launch against a fixed budget gateway.

Preparation has no process/network/credential effect. Generic execute(prepared)
refuses arbitrary artifacts. The supervised container entrypoint recomputes its
plan and uses an explicitly configured native controller route. User-host Docker
and real-provider acceptance are unverified.
"""
import hashlib,json,math,os,re,sys
from pathlib import Path
from urllib.parse import urlsplit
from .native import catalog_names

def plan(binary,sha256,catalog,controller_socket,modules,python,gateway,model,seconds,max_turns):
 paths=[Path(p).absolute() for p in [binary,modules,python]]
 for path in paths:
  if any(p.is_symlink() for p in [path,*path.parents]):raise ValueError('fixed prepared paths required')
 binary,modules,python=paths
 if not binary.is_file() or not os.access(binary,os.X_OK) or not re.fullmatch('[a-f0-9]{64}',sha256):raise ValueError('operator-pinned unmodified executable required')
 h=hashlib.sha256()
 with binary.open('rb') as stream:
  for chunk in iter(lambda:stream.read(1<<20),b''):h.update(chunk)
 if h.hexdigest()!=sha256:raise ValueError('client binary hash mismatch')
 if not python.is_file() or not os.access(python,os.X_OK) or not (modules/'korix_adapter/__init__.py').is_file():raise ValueError('prepared Python and modules required')
 url=urlsplit(gateway)
 if url.scheme!='http' or url.hostname!='127.0.0.1' or not url.port or url.username or url.password or url.path not in {'','/'} or url.query or url.fragment:raise ValueError('controller-owned loopback gateway only; direct paid bypass forbidden')
 if not isinstance(model,str) or not re.fullmatch(r'anthropic/claude-[a-z0-9][a-z0-9.-]{0,100}',model):raise ValueError('explicit actual Claude OpenRouter model required, no arbitrary-model substitute')
 if type(seconds) not in (int,float) or not math.isfinite(seconds) or not 0<seconds<=1800 or type(max_turns) is not int or not 1<=max_turns<=100:raise ValueError('bounded experiment required')
 names=catalog_names(catalog)
 allowed={'wait_tool','get_alerts','get_service_env','get_service_config','get_metrics','get_traces','get_services','get_operations','get_dependency_graph','benchmark_status','get_env','set_env','submit_diagnosis','logs','app_status','app_metrics','http_get','service_status','service_metrics','service_logs','service_http_get','read_source','write_source','rebuild_app','postgres_lock_status','release_postgres_lock','restart_app','restart_service','set_service_env','set_service_config','reconnect_service','restore_service_cpu','restore_sqlite_backup','replay_acknowledged_work','submit'}
 if not names or not names<=allowed or 'submit' not in names:raise ValueError('fixed native application MCP catalog with terminal submission required')
 socket=Path(controller_socket).absolute()
 if any(p.is_symlink() for p in [socket,*socket.parents]):raise ValueError('private non-symlink socket required')
 mcp={'mcpServers':{'korix':{'type':'stdio','command':str(python),'args':['-m','korix_adapter','--socket',str(socket),'--catalog','tools.json'],'env':{'PYTHONPATH':str(modules),'PYTHONDONTWRITEBYTECODE':'1'}}}}
 # No dangerous permission bypass: only declared MCP tools may be approved.
 # --tools does not disable MCP tools; strict-mcp-config excludes user servers.
 args=[str(binary),'-p','--output-format','stream-json','--verbose','--no-session-persistence','--setting-sources','','--strict-mcp-config','--mcp-config','mcp.json','--tools','','--allowedTools',','.join('mcp__korix__'+n for n in sorted(names)),'--disable-slash-commands','--model',model,'--max-turns',str(max_turns)]
 return {'kind':'Claude Code prepared launch, NOT executed','argv':args,'public_environment':{'ANTHROPIC_BASE_URL':gateway.rstrip('/'),'ANTHROPIC_API_KEY':'','ANTHROPIC_MODEL':model,'ANTHROPIC_DEFAULT_HAIKU_MODEL':model,'ANTHROPIC_DEFAULT_SONNET_MODEL':model,'ANTHROPIC_DEFAULT_OPUS_MODEL':model,'CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC':'1'},'ephemeral_gateway_bearer_required':True,'mcp':mcp,'catalog':catalog,'timeout_seconds':seconds,'binary_sha256':sha256,'secret_policy':'provider key remains controller-side; never collect Claude subscription tokens','execution_ready':False,'implementation_ready':True,'blockers':['current model/provider access and owner budget allowance','operator-run native route and prepared runtime configuration','user-host Docker and real-provider acceptance unverified'],'spend_authority':None}

def execute(prepared):
 # No caller flag can turn a configuration artifact into execution authority.
 raise RuntimeError('Claude execution held: generic prepared artifacts do not authorize execution; use configured supervised native entrypoint')

def main():
 """Container-only operator entrypoint; supervisor owns route/socket/deadline."""
 import argparse,subprocess,tempfile
 from .control import load_bounded
 p=argparse.ArgumentParser();p.add_argument('--binary',required=True);p.add_argument('--sha256',required=True);p.add_argument('--catalog',required=True);p.add_argument('--max-turns',type=int,required=True);a=p.parse_args()
 if os.environ.get('KORIX_NATIVE_ENVELOPE')!='full-client' or not os.environ.get('ANTHROPIC_AUTH_TOKEN') or not os.environ.get('KORIX_CONTROLLER_SOCKET'):raise ValueError('supervised native controller runtime required')
 catalog=load_bounded(a.catalog);model=os.environ['KORIX_ANTHROPIC_MODEL'];seconds=float(os.environ.get('KORIX_AGENT_SECONDS','1800'))
 prepared=plan(a.binary,a.sha256,catalog,os.environ['KORIX_CONTROLLER_SOCKET'],Path(__file__).resolve().parent.parent,str(Path(sys.executable).resolve()),os.environ['ANTHROPIC_BASE_URL'],model,seconds,a.max_turns)
 # Do not accept arbitrary prepared artifacts. Recomputed plan pins binary,
 # routes and catalog; only supervisor supplies ephemeral local authentication.
 with tempfile.TemporaryDirectory(prefix='korix-claude-',dir=os.environ.get('TMPDIR')) as directory:
  root=Path(directory);root.chmod(0o700);(root/'tools.json').write_text(json.dumps(catalog,separators=(',',':')));(root/'mcp.json').write_text(json.dumps(prepared['mcp'],separators=(',',':')))
  for path in root.iterdir():path.chmod(0o600)
  env={k:v for k,v in os.environ.items() if k.startswith(('KORIX_','PYTHON','PATH','TMPDIR'))}
  env.update(prepared['public_environment']);env['ANTHROPIC_AUTH_TOKEN']=os.environ['ANTHROPIC_AUTH_TOKEN'];env['ANTHROPIC_API_KEY']='';env['HOME']=str(root);env['CLAUDE_CONFIG_DIR']=str(root/'config');env['DISABLE_TELEMETRY']='1';env['DISABLE_ERROR_REPORTING']='1';env['DISABLE_AUTOUPDATER']='1'
  task=os.environ.get('KORIX_TASK')
  if not task:raise ValueError('controller task required')
  proc=subprocess.run(prepared['argv'],input=task,text=True,cwd=root,env=env,timeout=seconds)
  raise SystemExit(proc.returncode)
if __name__=='__main__':main()
