"""Exact pinned mitigation_task_main orchestration with explicit Docker ports.

This is actual source control flow, not full upstream environment compatibility.
No Kubernetes/conductor/HTTP provider imports. Only explicit env/source undo scopes run.
Unknown controller evidence overrides upstream submit-on-inconclusive with STOP.
"""
import ast,asyncio,hashlib,json,logging,math,time,types
from pathlib import Path
from .stratus import _run_graph,load_graph,budget_config
from .stratus_summary import summarize,verify as verify_summary
from .stratus_oracle import StatusOracle
from .stratus_http import HTTPOracle
from .rollback import EnvRollback
from .telemetry import ActionTelemetry
from .native import catalog_names

DRIVER='clients/stratus/stratus_agent/driver/driver.py'
SHA='3b9e60c336b42480f06091caedfa632d2849eec09180d94d7e0c5757534d3d46'
PROMPT_SHA='be0761c29c246b6b85c4853853fdba9e1e7c98bd9366abeae3543ebb6672d71f'
ROLLBACK='clients/stratus/stratus_agent/rollback_agent.py'
ROLLBACK_SHA='123ad76211f93adb498ce3c7750e4debd39c611cb15aaeb07922498afecce588'

def load(source,ports,function="mitigation_task_main"):
 path=Path(source).absolute()/DRIVER
 if any(p.is_symlink() for p in [path,*path.parents]) or not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest()!=SHA:raise ValueError('exact pinned driver source required')
 if function not in {'mitigation_task_main','diagnosis_with_localization_task_main'}:raise ValueError('fixed source entry required')
 tree=ast.parse(path.read_text());nodes=[n for n in tree.body if isinstance(n,(ast.FunctionDef,ast.AsyncFunctionDef)) and n.name in {function,'mitigation_submission_requested'}]
 if len(nodes)!=2:raise ValueError('actual driver functions required')
 scope=dict(ports);exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-Stratus-driver','exec'),scope)
 return scope[function]

async def run(channel,task,catalog,source,http_contract,max_steps=20,max_seconds=1800,max_attempts=10,full_client=False,retry_mode=None,clock=time.monotonic,start_stage="diagnosis",private_capture=None,metrics_thresholds=None,source_editable_paths=None,controller_output_bound=None,stage_observer=None,stage_sleep=asyncio.sleep,capability_preflight=False,graph_service=None,alert_namespace=None):
 if type(capability_preflight) is not bool:raise ValueError('explicit capability preflight switch required')
 if private_capture is not None and (not isinstance(private_capture,dict) or private_capture):raise ValueError('empty controller-private capture required')
 if start_stage not in {'setup','diagnosis','mitigation','done'}:raise ValueError('controller-verified driver stage required')
 if start_stage=='done':return {'agent':'actual-pinned-Stratus-driver-Docker-port','submitted':False,'repair_passed':None,'stages':[],'controller_stage':'done','full_upstream_environment_compatibility':False}
 names=catalog_names(catalog);graph_mode=graph_service is not None;source_mode=source_editable_paths is not None;mixed_mode=source_mode and {'get_env','set_env'}<=names
 allowed={'benchmark_status','logs','app_status','http_get','submit_diagnosis','submit'}|({'read_source','write_source','rebuild_app'} if source_mode else {'get_env','set_env'})
 if graph_mode:
  if source_mode:allowed|={'read_source','write_source','rebuild_app'}
  allowed={'benchmark_status','service_status','service_http_get','service_logs','get_service_env','set_service_env','get_service_config','set_service_config','submit_diagnosis','submit'}|({'read_source','write_source','rebuild_app'} if source_mode else set())
 if mixed_mode:allowed|={'get_env','set_env'}
 if metrics_thresholds is not None:allowed.add('service_metrics' if graph_mode else 'app_metrics')
 allowed|=names&{'wait_tool','get_alerts','get_metrics','get_traces','get_services','get_operations','get_dependency_graph'}
 required={'service_status','service_http_get','submit_diagnosis','submit'} if graph_mode else allowed-{'logs','benchmark_status','get_metrics','get_traces','get_services','get_operations','get_dependency_graph','wait_tool','get_alerts'}
 if not names<=allowed or not required<=names:raise ValueError('fixed visible-env or explicit source-only rollback catalog required; mixed/general catalogs unsupported')
 if not isinstance(task,str) or not task or type(full_client) is not bool:raise ValueError('complete task and explicit envelope required')
 if type(max_steps) is not int or not 1<=max_steps<=64 or type(max_attempts) is not int or not 1<=max_attempts<=10:raise ValueError('bounded source stages/retries required')
 if type(max_seconds) not in (int,float) or not math.isfinite(max_seconds) or not 0<max_seconds<=1800:raise ValueError('bounded shared deadline required')
 load(source,{}) # Verify orchestration before any observation/inference/effect.
 config=budget_config(source);verify_summary(source)
 rollback_path=Path(source).absolute()/ROLLBACK
 if any(p.is_symlink() for p in [rollback_path,*rollback_path.parents]) or not rollback_path.is_file() or hashlib.sha256(rollback_path.read_bytes()).hexdigest()!=ROLLBACK_SHA:raise ValueError('exact deterministic rollback source required')
 prompt_path=Path(source).absolute()/'clients/stratus/configs/mitigation_agent_prompts.yaml'
 if any(p.is_symlink() for p in [prompt_path,*prompt_path.parents]) or hashlib.sha256(prompt_path.read_bytes()).hexdigest()!=PROMPT_SHA:raise ValueError('exact driver prompt source required')
 mode=config['retry_mode'] if retry_mode is None else retry_mode
 if mode not in {'none','naive','validate'}:raise ValueError('actual driver retry mode required')
 start=clock()
 if type(start) not in (int,float) or not math.isfinite(start):raise ValueError('finite monotonic clock required')
 deadline=start+max_seconds
 def remaining():
  now=clock()
  if type(now) not in (int,float) or not math.isfinite(now) or now<start or now>=deadline:raise RuntimeError('driver shared deadline exhausted; STOP')
  return deadline-now
 class Bounded:
  def call(self,name,args):remaining();result=channel.call(name,args);remaining();return result
 if start_stage=='setup' and stage_observer is None:raise ValueError('setup requires trusted controller stage observer')
 wait_stage=None
 if stage_observer is not None:
  from .stratus_lifecycle import load as load_stage_wait
  wait_stage=load_stage_wait(source,stage_observer,clock=clock,sleep=stage_sleep)
  start_stage=await wait_stage('setup',{'diagnosis','mitigation','done'},min(300,remaining()))
  if start_stage=='done':return {'agent':'actual-pinned-Stratus-driver-Docker-port','submitted':False,'repair_passed':None,'stages':[],'controller_stage':'done','full_upstream_environment_compatibility':False}
 trace=ActionTelemetry(Bounded(),maximum=1024)
 if graph_mode and source_mode:
  from .graph_source_rollback import GraphSourceRollback
  journal=GraphSourceRollback(trace,catalog,source_editable_paths,controller_output_bound)
 elif graph_mode:
  from .graph_rollback import GraphRollback
  journal=GraphRollback(trace,catalog)
 elif mixed_mode:
  from .mixed_rollback import MixedRollback
  journal=MixedRollback(trace,catalog,source_editable_paths,controller_output_bound)
 elif source_mode:
  from .source_rollback import SourceRollback
  journal=SourceRollback(trace,catalog,source_editable_paths,controller_output_bound)
 else:journal=EnvRollback(trace,catalog)
 status=StatusOracle(source,trace,'service_status',[graph_service]) if graph_mode else StatusOracle(source,trace);http=HTTPOracle(source,trace,http_contract,graph_service)
 observers=[status,http]
 if metrics_thresholds is not None:
  from .stratus_metrics import MetricsOracle
  observers.append(MetricsOracle(source,trace,metrics_thresholds,graph_service))
 if alert_namespace is not None:
  if 'get_alerts' not in names:raise ValueError('alert oracle requires controller alert catalog')
  from .stratus_alerts import build
  observers.append(build(source,trace,alert_namespace,deadline,clock=clock))
 # Validate fixed public observers before first inference; never use hidden grade.
 def observe():
  values=[]
  for oracle in observers:
   remaining();value=oracle.sample();remaining()
   if value.success is None:raise RuntimeError('driver observation unknown; STOP')
   values.append(value)
  return all(v.success is True for v in values),values
 observe()
 if capability_preflight:
  from .stratus_preflight import controller_preflight
  controller_preflight(source,trace)
 graph=load_graph(source);stages=[];accepted={};captured={}
 class Diagnosis:
  def call(self,name,args):
   result=trace.call(name,args)
   if name=='submit_diagnosis' and result.get('ok') is True:accepted.update(args=args,receipt=result.get('output',''))
   return result
 diagnosis_statistics=None
 if start_stage=='diagnosis':
  from langchain_core.messages import HumanMessage,SystemMessage
  import yaml
  diagnosis_root=Path(source).absolute()
  diagnosis_config={'max_step':min(max_steps,config['diagnosis_steps']),'prompts_path':'diagnosis_agent_prompts.yaml'}
  diagnosis_prompts={'system':'Diagnose only with declared read-only Docker tools. No Kubernetes, mutation or hidden evaluator.','user':'Application: {app_name}\n{app_description}\nScope: {app_namespace}\nAt most {max_step} tool steps.'}
  class DiagnosisYAML:
   @staticmethod
   def safe_load(text):
    if text==(diagnosis_root/'clients/stratus/configs/diagnosis_agent_config.yaml').read_text():return dict(diagnosis_config)
    if text==(diagnosis_root/'clients/stratus/configs/diagnosis_agent_prompts.yaml').read_text():return dict(diagnosis_prompts)
    return yaml.safe_load(text)
  async def diagnosis_run(messages):
   text='\n'.join(str(m.content) for m in messages)
   result=await asyncio.wait_for(_run_graph(Diagnosis(),text,catalog,source,max_steps,False,full_client,'diagnosis',graph,captured,initial_messages=messages if full_client else None),remaining());stages.append(result)
   agent=types.SimpleNamespace(callback=types.SimpleNamespace(usage_metadata={'controller-authoritative':{'input_tokens':None,'output_tokens':None,'total_tokens':None}}))
   return agent,captured['state'],captured['events']
  diagnosis_ports={'__file__':str(diagnosis_root/DRIVER),'Path':Path,'yaml':DiagnosisYAML,'logger':logging.getLogger('korix.actual-diagnosis-driver'),'time':types.SimpleNamespace(perf_counter=time.perf_counter),'SystemMessage':SystemMessage,'HumanMessage':HumanMessage,'get_app_info':lambda:{'app_name':'declared Docker application','descriptions':task,'namespace':'opaque-controller-scope'},'diagnosis_single_run':diagnosis_run}
  diagnosis_entry=load(source,diagnosis_ports,'diagnosis_with_localization_task_main')
  diagnosis_statistics,last_state,diagnosis_events=await asyncio.wait_for(diagnosis_entry(),remaining())
  summary=summarize(source,trace,last_state,full_client)
  if wait_stage is not None:
   controller_stage=await wait_stage('diagnosis',{'mitigation','done'},min(300,remaining()))
   if controller_stage=='done':
    if private_capture is not None:private_capture['trajectories']=[{'stage':'diagnosis','events':captured['events']}]
    return {'agent':'actual-pinned-Stratus-driver-Docker-port','submitted':False,'diagnosis_submitted':bool(accepted),'repair_passed':None,'stages':stages,'controller_stage':'done','diagnosis_statistics':diagnosis_statistics,'client_statistics':None,'full_upstream_environment_compatibility':False}
 else:summary='No diagnosis summary is available because this benchmark starts at mitigation.'
 # Supply source config through a data-only YAML port. Prompts are explicitly
 # Docker-native instead of silently asking the agent for Kubernetes commands.
 from langchain_core.messages import HumanMessage,SystemMessage
 root=Path(source).absolute();driver_path=root/DRIVER
 base_config={'max_step':min(max_steps,config['mitigation_steps']),'max_retry_attempts':min(max_attempts,config['mitigation_retry_attempts']),'retry_mode':mode,'prompts_path':'mitigation_agent_prompts.yaml'}
 prompts={'system':'Mitigate only the declared Docker tools. No Kubernetes, shell or hidden evaluator.','user':'{app_description}\nDiagnosis summary (claim, not truth): {faults_info}','retry_user':'Previous fixed public observation: {last_result}\nReflection: {reflection}'}
 import yaml
 class YAML:
  @staticmethod
  def safe_load(text):
   if text== (root/'clients/stratus/configs/mitigation_agent_config.yaml').read_text():return dict(base_config)
   if text== (root/'clients/stratus/configs/mitigation_agent_prompts.yaml').read_text():return dict(prompts)
   return yaml.safe_load(text)
 # Agent callback statistics are client-reported only. The common controller
 # owns real billing. Unknown usage stays None, never an invented zero.
 async def stage(messages):
  text='\n'.join(str(m.content) for m in messages)
  requested=False;capture={}
  class Mitigation:
   def call(self,name,args):
    nonlocal requested
    remaining()
    if name=='submit':
     if args or requested:raise RuntimeError('one local mitigation completion required')
     if source_mode and journal.dirty:raise RuntimeError('source edits require confirmed rebuild before observation/submission')
     requested=True;return {'ok':True,'output':'local completion; independent grading not submitted'}
    if graph_mode and name in {'set_service_env','set_service_config'}:return {'ok':True,'output':json.dumps(journal.call(name,args),separators=(',',':'))}
    if mixed_mode and name in {'write_source','set_env'}:return {'ok':True,'output':json.dumps(journal.call('change_source' if name=='write_source' else 'change_env',args),separators=(',',':'))}
    if name==('write_source' if source_mode else 'set_env'):return {'ok':True,'output':json.dumps(journal.call('change',args),separators=(',',':'))}
    if source_mode and name=='rebuild_app':return {'ok':True,'output':json.dumps(journal.call('rebuild',args),separators=(',',':'))}
    return trace.call(name,args)
  result=await asyncio.wait_for(_run_graph(Mitigation(),text,catalog,source,max_steps,False,full_client,'repair',graph,capture,initial_messages=messages if full_client else None),remaining());stages.append(result)
  if not requested:raise RuntimeError('driver stage ended without completion')
  state=capture['state'];state.values['executed_commands']=['accepted-visible-env-change-'+str(i+1) for i in range(len(journal.entries))]
  agent=types.SimpleNamespace(callback=types.SimpleNamespace(usage_metadata={'controller-authoritative':{'input_tokens':None,'output_tokens':None,'total_tokens':None}}),async_tools=[])
  return agent,state,capture['events']
 # Reuse the exact deterministic rollback loop too. Its catch-and-continue
 # behavior must not turn an unconfirmed controller effect into another action.
 rollback_path=root/ROLLBACK
 if any(p.is_symlink() for p in [rollback_path,*rollback_path.parents]) or hashlib.sha256(rollback_path.read_bytes()).hexdigest()!=ROLLBACK_SHA:raise ValueError('exact deterministic rollback source required')
 rollback_tree=ast.parse(rollback_path.read_text());rollback_nodes=[n for n in rollback_tree.body if isinstance(n,ast.AsyncFunctionDef) and n.name=='perform_rollback']
 if len(rollback_nodes)!=1:raise ValueError('pinned rollback function required')
 rollback_failed=False
 class RollbackClient:
  async def __aenter__(self):
   if rollback_failed:raise RuntimeError('rollback channel stopped')
   return self
  async def __aexit__(self,*args):return False
  async def call_tool(self,name):
   nonlocal rollback_failed
   if rollback_failed or name!='rollback_command':raise RuntimeError('rollback channel stopped')
   try:
    remaining();result=journal.call('rollback',{});remaining()
    return [types.SimpleNamespace(text=json.dumps(result,separators=(',',':')))]
   except Exception:rollback_failed=True;raise
 rollback_scope={'logger':logging.getLogger('korix.actual-rollback'),'RollbackResult':lambda steps,rollback_stack:types.SimpleNamespace(steps=steps,rollback_stack=rollback_stack),'get_client':lambda _:RollbackClient()}
 exec(compile(ast.Module(body=rollback_nodes,type_ignores=[]),'pinned-Stratus-perform-rollback','exec'),rollback_scope)
 async def rollback(commands,session_id=None):
  result=await rollback_scope['perform_rollback'](commands,session_id)
  if rollback_failed or journal.entries:raise RuntimeError('rollback unconfirmed; no reflection/retry')
  if source_mode:journal.call('rebuild',{})
  return result
 final=False;unknown=False;observations=[]
 def validate(oracles,deadline=None):
  nonlocal unknown
  try:
   values=[]
   for oracle in observers:
    remaining();value=oracle.validate() if alert_namespace is not None and oracle is observers[-1] else oracle.sample();remaining()
    if value.success is None:raise RuntimeError('public observation unknown; STOP')
    values.append(value)
   result=(all(v.success is True for v in values),values);observations.append(result[0]);return result
  except Exception:unknown=True;raise
 async def submit(*args,**kwargs):
  nonlocal final
  remaining()
  if unknown or final:raise RuntimeError('unknown evidence or duplicate terminal submit; STOP')
  result=trace.call('submit',{})
  if result.get('ok') is not True:raise RuntimeError('terminal submission refused')
  final=True
 ports={'__file__':str(driver_path),'Path':Path,'yaml':YAML,'logger':logging.getLogger('korix.actual-driver'),'time':types.SimpleNamespace(monotonic=clock,perf_counter=time.perf_counter),'SystemMessage':SystemMessage,'HumanMessage':HumanMessage,'get_app_info':lambda:{'app_name':'declared Docker application','descriptions':task+'\nAccepted diagnosis claim: '+json.dumps(accepted),'namespace':'opaque-controller-scope'},'ClusterStateOracle':lambda _:status,'AlertOracle':lambda *a,**kw:http,'get_validation_deadline':lambda:deadline,'OracleResult':status.Result,'mitigation_agent_single_run':stage,'mitigation_agent_retry_run':stage,'generate_run_summary':lambda state,prompt:summarize(source,trace,state,full_client,kind='retry'),'perform_rollback':rollback,'manual_submit_tool':submit,'validate_oracles':validate}
 driver=load(source,ports)
 stats,trajectory,state=await asyncio.wait_for(driver(summary),remaining())
 if not final:
  # Upstream retry_mode=none returns without manual_submit_tool; bridge that
  # completion to the same single controller terminal boundary explicitly.
  if mode!='none':raise RuntimeError('actual driver returned without final submission')
  await submit()
 if private_capture is not None:private_capture['trajectories']=([{'stage':'diagnosis','events':captured['events']}] if start_stage=='diagnosis' else [])+trajectory
 return {'agent':'actual-pinned-Stratus-mitigation-driver-Docker-port','source_function':'mitigation_task_main','retry_mode':mode,'stages':stages,'weak_observation_results':observations,'submitted':final,'repair_passed':None,'client_statistics':stats,'diagnosis_statistics':diagnosis_statistics,'trajectory_stages':[{'stage':entry['stage'],'event_count':len(entry['events'])} for entry in trajectory],'scoped_action_telemetry':trace.snapshot(),'full_upstream_environment_compatibility':False,'rollback_scope':'mixed declared graph keys and source candidates' if graph_mode and source_mode else 'declared graph env/config keys' if graph_mode else 'mixed visible environment and small source candidates' if mixed_mode else 'explicit small source candidates' if source_mode else 'visible-environment only','numeric_metrics_observation':metrics_thresholds is not None,'unsupported':['Kubernetes control plane','unrestricted destructive data/image rollback','unrestricted source rollback','automatic telemetry deployment/instrumentation']}

def main():
 import argparse,os
 from .control import controller,load_bounded
 from .stratus_profile import controls
 p=argparse.ArgumentParser(description=__doc__)
 for name in ['source','catalog','http-contract']:p.add_argument('--'+name,required=True)
 p.add_argument('--alert-namespace');p.add_argument('--graph-service');p.add_argument('--controller-lifecycle',action='store_true');p.add_argument('--capability-preflight',action='store_true');p.add_argument('--source-editable-paths',help='explicit source-only undo scope JSON');p.add_argument('--controller-output-bound',type=int);p.add_argument('--metrics-thresholds',help='explicit disclosed numeric weak observation JSON, not hidden evaluation');p.add_argument('--private-trajectory-dir');p.add_argument('--run-id');p.add_argument('--max-steps',type=int,default=20);p.add_argument('--max-seconds',type=float,default=1800);p.add_argument('--max-attempts',type=int,default=10);p.add_argument('--retry-mode',choices=['none','naive','validate']);p.add_argument('--start-stage',choices=['diagnosis','mitigation','done'],default='diagnosis');a=p.parse_args()
 if bool(a.private_trajectory_dir)!=bool(a.run_id):raise ValueError('private trajectory destination and opaque run ID required together')
 if a.private_trajectory_dir:
  from .stratus_trajectory import validate_destination
  validate_destination(a.private_trajectory_dir,a.run_id)
 private_capture={} if a.private_trajectory_dir else None
 limits=controls(os.environ,a.max_steps,int(a.max_seconds))
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
  from .stratus_lifecycle import controller_observer
  if a.controller_lifecycle and 'benchmark_status' not in catalog_names(load_bounded(a.catalog)):raise ValueError('explicit controller stage catalog required')
  result=asyncio.run(run(channel,os.environ.get('KORIX_TASK'),load_bounded(a.catalog),a.source,load_bounded(a.http_contract),limits['steps'],limits['seconds'],a.max_attempts,os.environ.get('KORIX_NATIVE_ENVELOPE')=='full-client',a.retry_mode,start_stage=a.start_stage,private_capture=private_capture,metrics_thresholds=load_bounded(a.metrics_thresholds) if a.metrics_thresholds else None,source_editable_paths=load_bounded(a.source_editable_paths) if a.source_editable_paths else None,controller_output_bound=a.controller_output_bound,capability_preflight=a.capability_preflight,graph_service=a.graph_service,alert_namespace=a.alert_namespace,stage_observer=controller_observer(channel) if a.controller_lifecycle else None))
 if private_capture is not None and private_capture.get('trajectories'):
  from .stratus_trajectory import save
  result['private_trajectory']=save(a.source,private_capture['trajectories'],a.private_trajectory_dir,a.run_id,result.get('diagnosis_statistics'),result.get('client_statistics'))
 print(json.dumps(result,separators=(',',':'),allow_nan=False))
if __name__=='__main__':
 try:main()
 except (ValueError,RuntimeError,OSError,KeyError,TimeoutError):raise SystemExit('Actual Stratus driver Docker port stopped; full compatibility not claimed.')
