"""Optional pinned upstream mini-sre run_stage with explicit scoped-command port.

Not upstream bash/conductor compatibility. The real loop/parser/session and
countdown logic run unchanged. Commands are parsed as a fixed controller call,
never executed by a shell. Backend calls use controller prompt transport and
must not retry a refused/unknown model call. No LiteLLM/provider credentials.
"""
import hashlib,json,os,sys,tempfile,time
from pathlib import Path
from korix_adapter.control import controller
from korix_adapter.chat_bridge import strict_json
root=Path(os.environ['KORIX_MINI_SRE_SOURCE']).resolve()
from korix_adapter.mini_source import verify
root=verify(root)
with tempfile.TemporaryDirectory(prefix='mini-scoped-') as home:
 os.environ['AGENT_LOGS_DIR']=home
 sys.path.insert(0,str(root))
 from clients.mini_sre import driver
 from clients.mini_sre.backends import Reply
 from clients.mini_sre.tools import CommandResult
 from korix_adapter.mini_profile import controls
 limits=controls(os.environ)
 driver.HARD_CAP=limits['command_cap'];driver.WRAP_UP_CALLS=limits['wrap_up_calls'];driver.RETRY_WAIT_S=0
 deadline=time.monotonic()+limits['seconds']
 submitted=False
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
  class Backend:
   def complete(self,messages,*,step_dir):
    raw=json.dumps({'port':'mini-sre-scoped-command','messages':messages},separators=(',',':'))
    if len(raw.encode())>32768:raise ValueError('complete upstream session exceeds prompt bound; no truncation')
    result=channel.call('llm',{'prompt':raw})
    if not result['ok']:raise RuntimeError('model refused; no upstream retry')
    return Reply(content=result.get('output',''),finish_reason='stop')
  def command(text,timeout,cwd=None):
   global submitted
   if not text.startswith('korix-tool '):raise ValueError('shell commands unsupported by explicit scoped port')
   parts=text.split(' ',2)
   if len(parts)!=3 or parts[1] not in {'get_env','set_env','submit_diagnosis','logs','app_status','app_metrics','restart_app','submit'}:raise ValueError('scoped command required')
   args=strict_json(parts[2])
   if not isinstance(args,dict) or any(not isinstance(v,str) for v in args.values()):raise ValueError('string args required')
   result=channel.call(parts[1],args)
   if not result['ok']:raise RuntimeError('action refused; stop')
   if parts[1]=='submit':submitted=True
   return CommandResult(result.get('output',''),'',0,0)
  driver.run_command=command
  # Controller completion moves the local loop out of mitigation. No fake
  # upstream conductor submission receipt or hidden diagnosis is manufactured.
  driver.conductor_status=lambda:{'stage':'finished' if submitted else 'mitigation','agent_remaining_seconds':max(0.,deadline-time.monotonic())}
  session=driver.Session(pass_reasoning=False)
  session.open({'role':'system','content':driver.mini.system_text()},os.environ['KORIX_TASK']+'\nScoped port: one bash block containing korix-tool NAME JSON_OBJECT. No shell commands. Use only explicitly declared get_env, set_env, submit_diagnosis, logs, app_status, app_metrics, restart_app, submit tools. The controller may refuse undeclared tools.')
  transcript=driver.Transcript(Path(home)/'transcript.jsonl')
  try:outcome=driver.run_stage(Backend(),session,transcript,Path(home)/'steps',stage='mitigation',work_dir=home,run_ends=deadline)
  finally:transcript.close()
  if not submitted or outcome.termination_reason!='submitted_by_command':raise RuntimeError('upstream loop did not submit')
  print(json.dumps({'source':'SREGym mini_sre run_stage','port':'scoped command; no bash/conductor compatibility','submitted':True,'calls':outcome.model_calls,'commands':outcome.commands_used,'repair_passed':None}))
