"""Private exact-source trajectory export, never public result projection.

Full messages can include private app observations/source. The caller explicitly
selects a fresh controller-private directory. No logs or raw contents returned.
"""
import ast,contextlib,csv,hashlib,json,logging,os,re
from datetime import datetime
from pathlib import Path
from .stratus_driver import DRIVER,SHA

def validate_destination(destination,run_id):
 if not isinstance(run_id,str) or not re.fullmatch('[a-z0-9][a-z0-9-]{0,62}',run_id):raise ValueError('opaque run ID required')
 root=Path(destination).absolute()
 if root.exists() or any(p.is_symlink() for p in [root,*root.parents]) or not root.parent.is_dir():raise ValueError('fresh private controller destination required')
 return root

def save(source,trajectories,destination,run_id,diagnosis_statistics=None,mitigation_statistics=None):
 path=Path(source).absolute()/DRIVER
 if any(p.is_symlink() for p in [path,*path.parents]) or not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest()!=SHA:raise ValueError('exact pinned driver required')
 root=validate_destination(destination,run_id)
 if not isinstance(trajectories,list) or not 1<=len(trajectories)<=32 or any(not isinstance(t,dict) or set(t)!={'stage','events'} or not isinstance(t['stage'],str) or not re.fullmatch('[a-zA-Z0-9_-]{1,64}',t['stage']) or not isinstance(t['events'],list) or len(t['events'])>128 for t in trajectories):raise ValueError('bounded exact graph trajectories required')
 tree=ast.parse(path.read_text());nodes=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='save_combined_trajectory']
 if len(nodes)!=1:raise ValueError('source trajectory helper required')
 scope={'Path':Path,'os':os,'json':json,'contextlib':contextlib,'datetime':datetime,'timestamp':'private','logger':logging.getLogger('korix.private-trajectory')}
 exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-save-combined-trajectory','exec'),scope)
 root.mkdir(mode=0o700)
 try:
  output=scope['save_combined_trajectory'](trajectories,run_id,output_dir=root)
  if output is None or output.parent!=root or not output.is_file() or output.is_symlink() or output.stat().st_size>8<<20:raise RuntimeError('complete bounded private trajectory required')
  output.chmod(0o600)
  rows=[json.loads(line) for line in output.read_text().splitlines()]
  if rows[0].get('total_events')!=sum(len(t['events']) for t in trajectories) or sum(row.get('type')=='event' for row in rows)!=rows[0]['total_events'] or any('error' in row for row in rows):raise RuntimeError('source trajectory serialization incomplete')
  event_count=rows[0]['total_events']
  csv_path=None
  if diagnosis_statistics is not None or mitigation_statistics is not None:
   columns=['agent_name','input_tokens','output_tokens','total_tokens','time','steps','num_retry_attempts','rollback_stack','oracle_results']
   rows=[]
   if diagnosis_statistics is not None:
    if not isinstance(diagnosis_statistics,dict) or any(c not in diagnosis_statistics for c in columns[1:]):raise RuntimeError('complete diagnosis statistics required')
    rows.append(dict(diagnosis_statistics,agent_name='diagnosis_agent'))
   if mitigation_statistics is not None:
    if not isinstance(mitigation_statistics,dict):raise RuntimeError('complete mitigation statistics required')
    if isinstance(mitigation_statistics.get('agent_name'),str):
     # Exact retry_mode=none returns scalar columns; retry modes return lists.
     if any(c not in mitigation_statistics for c in columns):raise RuntimeError('complete scalar mitigation statistics required')
     rows.append(dict(mitigation_statistics))
    else:
     if any(not isinstance(mitigation_statistics.get(c),list) for c in columns):raise RuntimeError('complete aligned mitigation statistics required')
     length=len(mitigation_statistics['agent_name'])
     if not 1<=length<=32 or any(len(mitigation_statistics[c])!=length for c in columns):raise RuntimeError('unaligned mitigation statistics')
     rows.extend({c:mitigation_statistics[c][i] for c in columns} for i in range(length))
   # Unknown callback usage remains blank, not invented zero. These client
   # statistics exclude detached summaries and are NOT billing totals.
   for row in rows:
    for field in ['input_tokens','output_tokens','total_tokens']:
     value=row[field]
     if value is not None and (type(value) is not int or value<0):raise RuntimeError('invalid callback token count')
    if not isinstance(row['agent_name'],str) or not re.fullmatch('[a-zA-Z0-9_-]{1,64}',row['agent_name']):raise RuntimeError('bounded source stage name required')
   csv_path=root/(run_id+'_stratus_client_statistics.csv')
   with csv_path.open('x',newline='',encoding='utf-8') as stream:
    os.chmod(csv_path,0o600);writer=csv.DictWriter(stream,fieldnames=columns,extrasaction='ignore');writer.writeheader();writer.writerows(rows)
  return {'private_statistics_csv':str(csv_path) if csv_path else None,'statistics_billing_authority':False,'detached_summary_usage_included':False,'private_trajectory_file':str(output),'stage_count':len(trajectories),'event_count':event_count,'contains_private_messages':True,'public_share_allowed':False}
 except Exception:
  # Never report a silently partial trajectory as complete.
  raise RuntimeError('private trajectory export failed; inspect local directory') from None
