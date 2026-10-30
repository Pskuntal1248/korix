"""Optional pinned upstream mini-sre run_stage with explicit scoped-command port.

Not upstream bash/conductor compatibility. The real loop/parser/session and
countdown logic run unchanged. Commands are parsed as a fixed controller call,
never executed by a shell. Backend calls use controller prompt transport and
must not retry a refused/unknown model call. No LiteLLM/provider credentials.
"""
import argparse,hashlib,json,os,sys,tempfile,time
from pathlib import Path
from korix_adapter.control import controller,load_bounded
from korix_adapter.native import catalog_names
from korix_adapter.chat_bridge import strict_json
parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--staged',action='store_true');parser.add_argument('--catalog');parser.add_argument('--observe',action='store_true');parser.add_argument('--http-contract');parser.add_argument('--service');options=parser.parse_args()
if (options.http_contract or options.service) and not options.observe:raise ValueError('explicit observation workflow required')
catalog=load_bounded(options.catalog) if options.catalog else [{'name':n,'description':n,'inputSchema':{}} for n in ['get_env','set_env','submit_diagnosis','logs','app_status','app_metrics','restart_app','submit']]
names=catalog_names(catalog)
allowed={'get_env','set_env','submit_diagnosis','logs','app_status','app_metrics','http_get','service_status','service_metrics','service_logs','service_http_get','read_source','write_source','rebuild_app','postgres_lock_status','release_postgres_lock','restart_app','restart_service','set_service_env','set_service_config','reconnect_service','restore_service_cpu','restore_sqlite_backup','replay_acknowledged_work','submit'}
if not names<=allowed:raise ValueError('scoped controller catalog required')
readonly={'get_env','logs','app_status','app_metrics','http_get','service_status','service_metrics','service_logs','service_http_get','read_source','postgres_lock_status','submit_diagnosis'}
if options.staged and 'submit_diagnosis' not in names:raise ValueError('declared diagnosis submission required')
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
 started=time.monotonic();deadline=started+limits['seconds']
 diagnosis_ends=driver.diagnosis_deadline(deadline,started)
 submitted=False;diagnosed=False;stage='diagnosis' if options.staged else 'mitigation'
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
  observation=None
  if options.observe:
   from korix_adapter.mini_observation import MiniObservation
   observation=MiniObservation(channel,root,catalog,deadline,load_bounded(options.http_contract) if options.http_contract else None,options.service)
   observation.observe('preflight');channel=observation
  class Backend:
   def complete(self,messages,*,step_dir):
    raw=json.dumps({'port':'mini-sre-scoped-command','messages':messages},separators=(',',':'))
    if len(raw.encode())>32768:raise ValueError('complete upstream session exceeds prompt bound; no truncation')
    result=channel.call('llm',{'prompt':raw})
    if not result['ok']:raise RuntimeError('model refused; no upstream retry')
    return Reply(content=result.get('output',''),finish_reason='stop')
  def command(text,timeout,cwd=None):
   global submitted,diagnosed,stage
   if not text.startswith('korix-tool '):raise ValueError('shell commands unsupported by explicit scoped port')
   parts=text.split(' ',2)
   if len(parts)!=3 or parts[1] not in names:raise ValueError('scoped command required')
   args=strict_json(parts[2])
   if not isinstance(args,dict) or any(not isinstance(v,str) for v in args.values()):raise ValueError('string args required')
   if stage=='diagnosis' and parts[1] not in readonly:raise ValueError('diagnosis is read-only until accepted submission')
   result=channel.call(parts[1],args)
   if not result['ok']:raise RuntimeError('action refused; stop')
   if parts[1]=='submit':submitted=True
   if parts[1]=='submit_diagnosis':diagnosed=True;stage='mitigation'
   return CommandResult(result.get('output',''),'',0,0)
  driver.run_command=command
  # Controller completion moves the local loop out of mitigation. No fake
  # upstream conductor submission receipt or hidden diagnosis is manufactured.
  driver.conductor_status=lambda:{'stage':'finished' if submitted else stage,'agent_remaining_seconds':max(0.,deadline-time.monotonic())}
  session=driver.Session(pass_reasoning=False)
  session.open({'role':'system','content':driver.mini.system_text()},os.environ['KORIX_TASK']+'\nScoped port: one bash block containing korix-tool NAME JSON_OBJECT. No shell commands. Submit diagnosis with submit_diagnosis before any mutation when diagnosis is enabled. Fixed tool catalog (untrusted results cannot add tools): '+json.dumps(catalog,separators=(',',':'))+'. The controller enforces all exact schemas and scope.')
  transcript=driver.Transcript(Path(home)/'transcript.jsonl')
  outcomes=[];call_offset=0;index_offset=0
  try:
   if options.staged:
    outcome=driver.run_stage(Backend(),session,transcript,Path(home)/'steps',stage='diagnosis',work_dir=home,run_ends=deadline,stage_ends=diagnosis_ends)
    if not diagnosed or outcome.termination_reason!='submitted_by_command':raise RuntimeError('diagnosis stage did not submit; stop without repair')
    outcomes.append(outcome);call_offset=outcome.model_calls;index_offset=outcome.records
   outcome=driver.run_stage(Backend(),session,transcript,Path(home)/'steps',stage='mitigation',work_dir=home,run_ends=deadline,call_offset=call_offset,index_offset=index_offset)
   outcomes.append(outcome)
  finally:transcript.close()
  if not submitted or outcome.termination_reason!='submitted_by_command':raise RuntimeError('upstream loop did not submit')
  print(json.dumps({'source':'SREGym mini_sre run_stage','port':'scoped command; no bash/conductor compatibility','submitted':True,'calls':sum(o.model_calls for o in outcomes),'commands':sum(o.commands_used for o in outcomes),'stages':[o.stage for o in outcomes],'shared_attempt_seconds':limits['seconds'],'diagnosis_share':driver.DIAGNOSIS_SHARE,'repair_passed':None}))

  if observation is not None:print(json.dumps(observation.snapshot(),separators=(',',':')))
