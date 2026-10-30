"""Prepare an offline exact-source Stratus Docker port; actual-driver is explicit."""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .stratus import verify,EXPECTED,BUDGET_CONFIGS,budget_config
from .chat_bridge import strict_json
from .control import load_bounded
from .native import catalog_names

def prepare(source,wheels,catalog,base,destination,max_steps=20,max_seconds=1800,status_preflight=False,staged=False,workflow=False,thresholds=None,sustained_seconds=0,service=None,http_contract=None,diagnosis_summary=False,validate_retry=False,max_attempts=10,actual_driver=False,source_editable_paths=None,controller_output_bound=None,capability_preflight=False,controller_lifecycle=False,graph_service=None,alert_namespace=None):
 if alert_namespace is not None and not actual_driver:raise ValueError('alert oracle requires actual driver')
 if graph_service is not None and not actual_driver:raise ValueError('graph workflow requires actual driver')
 if type(controller_lifecycle) is not bool or controller_lifecycle and not actual_driver:raise ValueError('controller lifecycle requires actual driver')
 if type(capability_preflight) is not bool or capability_preflight and not actual_driver:raise ValueError('capability preflight requires actual driver')
 if source_editable_paths is not None and not actual_driver:raise ValueError('source undo requires actual driver')
 if type(actual_driver) is not bool or actual_driver and not validate_retry:raise ValueError('actual pinned driver requires explicit validate workflow')
 if actual_driver:
  from .stratus_driver import load
  load(source,{})
 if type(validate_retry) is not bool or validate_retry and (workflow or staged or status_preflight or diagnosis_summary or (thresholds is not None and not actual_driver) or service is not None or sustained_seconds!=0 or http_contract is None):raise ValueError('validate retry requires its own visible-env fixed HTTP workflow')
 if type(max_attempts) is not int or not 1<=max_attempts<=10:raise ValueError('source retry bound required')
 if type(diagnosis_summary) is not bool or diagnosis_summary and (not staged or workflow):raise ValueError('explicit diagnosis summary requires staged graph mode')
 if type(workflow) is not bool:raise ValueError('explicit workflow switch required')
 if (thresholds is not None or sustained_seconds!=0 or service is not None or http_contract is not None) and not workflow and not validate_retry:raise ValueError('workflow required for fixed postflight controls')
 if workflow and (staged or status_preflight):raise ValueError('workflow already includes stage/status controls')
 if type(staged) is not bool:raise ValueError('explicit staged switch required')
 if type(status_preflight) is not bool:raise ValueError('explicit preflight switch required')
 source=verify(source)
 reference_budget=budget_config(source)
 from .stratus_summary import verify as verify_summary,HASHES as SUMMARY_FILES
 if diagnosis_summary or validate_retry:verify_summary(source)
 from .stratus_oracle import result_type
 if status_preflight or workflow or validate_retry:result_type(source)
 wheels=Path(wheels);destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new context required')
 if type(max_steps) is not int or not 1<=max_steps<=64 or type(max_seconds) is not int or not 1<=max_seconds<=1800:raise ValueError('bounded graph required')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('immutable Python3.12 linux/amd64 base required')
 tools=load_bounded(catalog);names=catalog_names(tools)
 if status_preflight and 'app_status' not in names:raise ValueError('scoped app_status required for weak preflight')
 if validate_retry:
  from .stratus_http import HTTPOracle
  HTTPOracle(source,None,http_contract,graph_service)
  allowed={'benchmark_status','logs','app_status','http_get','submit_diagnosis','submit'}|({'read_source','write_source','rebuild_app'} if source_editable_paths is not None else {'get_env','set_env'})
  if graph_service is not None:
   
   allowed={'benchmark_status','service_status','service_http_get','service_logs','get_service_env','set_service_env','get_service_config','set_service_config','submit_diagnosis','submit'}|({'read_source','write_source','rebuild_app'} if source_editable_paths is not None else set())
   from .graph_rollback import GraphRollback
   GraphRollback(None,tools)
  if source_editable_paths is not None and {'get_env','set_env'}<=names:allowed|={'get_env','set_env'}
  if source_editable_paths is not None:
   from .source_rollback import SourceRollback
   SourceRollback(None,tools,source_editable_paths,controller_output_bound)
  if actual_driver and thresholds is not None:
   from .stratus_metrics import MetricsOracle
   if ('service_metrics' if graph_service is not None else 'app_metrics') not in names:raise ValueError('actual driver numeric metrics catalog required')
   MetricsOracle(source,None,thresholds,graph_service);allowed.add('service_metrics' if graph_service is not None else 'app_metrics')
  allowed|=names&{'wait_tool','get_alerts','get_metrics','get_traces','get_services','get_operations','get_dependency_graph'}
  required={'service_status','service_http_get','submit_diagnosis','submit'} if graph_service is not None else allowed-{'logs','benchmark_status','get_metrics','get_traces','get_services','get_operations','get_dependency_graph','wait_tool','get_alerts'}
  if not names<=allowed or not required<=names:raise ValueError('validate retry supports confirmed visible-env rollback only')
 if alert_namespace is not None:
  from .stratus_alerts import build
  if 'get_alerts' not in names:raise ValueError('controller alert catalog required')
  build(source,None,alert_namespace,1000)
 if controller_lifecycle and 'benchmark_status' not in names:raise ValueError('controller stage catalog required')
 if workflow:
  import math
  status_tool='service_status' if service is not None else 'app_status'
  metrics_tool='service_metrics' if service is not None else 'app_metrics'
  from .stratus_oracle import StatusOracle
  StatusOracle(source,None,status_tool,[service] if service is not None else None)
  if not {status_tool,'submit_diagnosis','submit'}<=names or type(sustained_seconds) not in (int,float) or not math.isfinite(sustained_seconds) or not 0<=sustained_seconds<=30:raise ValueError('workflow requires both stages/status and bounded observation window')
  if thresholds is not None:
   from .stratus_metrics import MetricsOracle
   if metrics_tool not in names:raise ValueError('workflow metrics catalog required')
   MetricsOracle(source,None,thresholds,service)
 if http_contract is not None:
  from .stratus_http import HTTPOracle
  if ('service_http_get' if service is not None or graph_service is not None else 'http_get') not in names:raise ValueError('fixed scoped HTTP tool required')
  HTTPOracle(source,None,http_contract,service or graph_service)
 if staged and 'submit_diagnosis' not in names:raise ValueError('scoped diagnosis submission required')
 modules=Path(__file__).resolve().parent
 lock=strict_json((modules/'stratus_wheels.json').read_text());versions=strict_json((modules/'stratus_dependencies.json').read_text())
 if not isinstance(lock,list) or len(lock)!=len(versions):raise ValueError('complete fixed wheel inventory required')
 normalize=lambda s:re.sub(r'[-_.]+','-',s).lower()
 if {normalize(i['name']):i['version'] for i in lock}!={normalize(n):v for n,v in versions.items()}:raise ValueError('dependency inventories differ')
 for item in lock:
  name=item['filename']
  if Path(name).name!=name or not name.endswith('.whl'):raise ValueError('wheel filename refused')
  wheel=wheels/name
  if any(p.is_symlink() for p in [wheel,*wheel.parents]) or not wheel.is_file() or wheel.stat().st_size>16<<20 or hashlib.sha256(wheel.read_bytes()).hexdigest()!=item['sha256']:raise ValueError('exact dependency wheel required')
 with tempfile.TemporaryDirectory(prefix='.stratus-context-',dir=destination.parent) as tmp:
  root=Path(tmp)/'context';root.mkdir();upstream=root/'upstream';upstream.mkdir()
  for name in (['clients/stratus/weak_oracles/alert_oracle.py'] if alert_namespace is not None else [])+list(EXPECTED)+list(BUDGET_CONFIGS)+(list(SUMMARY_FILES) if diagnosis_summary or validate_retry else [])+(['clients/stratus/stratus_agent/driver/driver.py','clients/stratus/configs/mitigation_agent_prompts.yaml','clients/stratus/stratus_agent/rollback_agent.py']+(['clients/stratus/stratus_agent/driver/preflight.py'] if capability_preflight else []) if actual_driver else [])+(['clients/stratus/weak_oracles/base_oracle.py'] if status_preflight or workflow or validate_retry else []):
   dest=upstream/name;dest.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source/name,dest)
  verify(upstream)
  if status_preflight or workflow:result_type(upstream)
  target=root/'korix_adapter';target.mkdir()
  for file in modules.glob('*.py'):
   if file.is_symlink():raise ValueError('module symlink refused')
   shutil.copyfile(file,target/file.name)
  for name in ['stratus_dependencies.json','stratus_wheels.json']:shutil.copyfile(modules/name,target/name)
  wheelout=root/'wheels';wheelout.mkdir();requirements=[]
  for item in lock:
   dest=wheelout/item['filename'];shutil.copyfile(wheels/item['filename'],dest)
   if hashlib.sha256(dest.read_bytes()).hexdigest()!=item['sha256']:raise ValueError('wheel changed during snapshot')
   requirements.append(item['name']+'=='+item['version']+' --hash=sha256:'+item['sha256'])
  (root/'requirements.txt').write_text('\n'.join(requirements)+'\n')
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  entry=['python3','-m','korix_adapter.supervisor','--timeout',str(max_seconds),'--','python3','-m','korix_adapter.stratus','--source','/opt/korix/upstream','--catalog','/opt/korix/tools.json','--max-steps',str(max_steps)]
  if workflow:
   entry[entry.index('korix_adapter.stratus')]='korix_adapter.stratus_workflow'
   entry += ['--max-seconds',str(max_seconds),'--sustained-seconds',str(sustained_seconds)]
   if service is not None:entry += ['--service',service]
   if http_contract is not None:
    (root/'http-contract.json').write_text(json.dumps(http_contract,separators=(',',':')))
    entry += ['--http-contract','/opt/korix/http-contract.json']
   if thresholds is not None:
    (root/'thresholds.json').write_text(json.dumps(thresholds,separators=(',',':')))
    entry += ['--thresholds','/opt/korix/thresholds.json']
  if validate_retry:
   entry[entry.index('korix_adapter.stratus')]='korix_adapter.stratus_driver' if actual_driver else 'korix_adapter.stratus_validate'
   (root/'http-contract.json').write_text(json.dumps(http_contract,separators=(',',':')))
   entry+=['--max-seconds',str(max_seconds),'--max-attempts',str(max_attempts),'--http-contract','/opt/korix/http-contract.json']
   if source_editable_paths is not None:
    (root/'source-editable.json').write_text(json.dumps(source_editable_paths,separators=(',',':')))
    entry+=['--source-editable-paths','/opt/korix/source-editable.json','--controller-output-bound',str(controller_output_bound)]
   if actual_driver and thresholds is not None:
    (root/'thresholds.json').write_text(json.dumps(thresholds,separators=(',',':')))
    entry+=['--metrics-thresholds','/opt/korix/thresholds.json']
  if alert_namespace is not None:entry+=['--alert-namespace',alert_namespace]
  if graph_service is not None:entry+=['--graph-service',graph_service]
  if controller_lifecycle:entry.append('--controller-lifecycle')
  if capability_preflight:entry.append('--capability-preflight')
  if status_preflight:entry.append('--status-preflight')
  if staged:entry.append('--staged')
  if diagnosis_summary:entry.append('--diagnosis-summary')
  step_index=entry.index('--max-steps')+1
  (root/'launch.py').write_text('import os,sys\nfrom korix_adapter.stratus_profile import controls\nlimits=controls(os.environ,'+str(max_steps)+','+str(max_seconds)+')\nentry='+repr(entry)+'\nentry[4]=str(limits["seconds"])\nentry['+str(step_index)+']=str(limits["steps"])\nos.execv(sys.executable,entry)\n')
  (root/'Dockerfile').write_text('\n'.join(['# Exact-source selected Docker workflow; real-host/provider acceptance unverified','FROM --platform=linux/amd64 '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0555 upstream /opt/korix/upstream','COPY --chmod=0555 wheels /opt/korix/wheels','COPY --chmod=0444 requirements.txt tools.json launch.py /opt/korix/',*(['COPY --chmod=0444 source-editable.json /opt/korix/'] if source_editable_paths is not None else []),*(['COPY --chmod=0444 thresholds.json /opt/korix/'] if thresholds is not None else []),*(['COPY --chmod=0444 http-contract.json /opt/korix/'] if http_contract is not None else []),'RUN --network=none python3 -m pip install --no-index --no-deps --require-hashes --find-links=/opt/korix/wheels -r /opt/korix/requirements.txt && python3 -m pip check && python3 -c "from korix_adapter.stratus import verify_dependencies; verify_dependencies()" && rm -r /opt/korix/wheels','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'client':'pinned-Stratus-driver-Docker-adaptation' if actual_driver else 'pinned-Stratus-BaseAgent-scoped-port','verified_container':False,'full_driver_compatibility':False,'transitive_source_audit':False,'platform':'linux/amd64','base':base,'max_steps':max_steps,'max_seconds':max_seconds,'reference_budget':reference_budget,'running_retry_attempts':max_attempts if validate_retry else 1,'validate_retry':validate_retry,'actual_driver_orchestration':actual_driver,'controller_lifecycle':controller_lifecycle,'graph_service':graph_service,'alert_namespace':alert_namespace,'rollback_scope':'small-source-candidates' if source_editable_paths is not None else 'visible-env' if validate_retry else None,'weak_status_preflight':status_preflight,'staged':staged,'diagnosis_summary':diagnosis_summary,'scoped_workflow':workflow,'weak_http_contract':http_contract is not None,'sustained_seconds':sustained_seconds,'observation_scope':'declared-service' if service is not None else 'single-app','files':files},indent=2)+'\n')
  if sum(p.stat().st_size for p in root.rglob('*') if p.is_file())>64<<20:raise ValueError('bounded graph context required')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['source','wheels','catalog','base','destination']:p.add_argument('--'+key,required=True)
 p.add_argument('--alert-namespace');p.add_argument('--graph-service');p.add_argument('--controller-lifecycle',action='store_true');p.add_argument('--capability-preflight',action='store_true');p.add_argument('--source-editable-paths',type=json.loads);p.add_argument('--controller-output-bound',type=int);p.add_argument('--http-contract',type=json.loads);p.add_argument('--service');p.add_argument('--max-steps',type=int,default=20);p.add_argument('--max-seconds',type=int,default=1800);p.add_argument('--status-preflight',action='store_true');p.add_argument('--staged',action='store_true');p.add_argument('--diagnosis-summary',action='store_true');p.add_argument('--validate-retry',action='store_true');p.add_argument('--actual-driver',action='store_true');p.add_argument('--max-attempts',type=int,default=10);p.add_argument('--workflow',action='store_true');p.add_argument('--thresholds',type=json.loads);p.add_argument('--sustained-seconds',type=float,default=0)
 prepare(**vars(p.parse_args()));print('Offline selected Stratus context prepared; user-host Docker/provider acceptance unverified.')
if __name__=='__main__':main()
