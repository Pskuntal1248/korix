"""Explicit local CLI product controls; controller allowance always wins.

No native sampling equivalence, account permission or aggregate spending grant.
No implicit extra helper/title/preflight calls or retry beyond controller scope.
"""
import math
FAMILIES={'codex','copilot','geminicli','opencode'}
def controls(environment,family):
 if family not in FAMILIES:raise ValueError('mapped local CLI family required')
 profile=environment.get('KORIX_PRODUCT_PROFILE','')
 if not profile:return {'supervisor_seconds':300,'client_seconds':290,'profile':'legacy-local-cli'}
 if profile!='sregym-'+family:raise ValueError('matching explicit local CLI profile required')
 try:seconds=float(environment['KORIX_AGENT_SECONDS']);steps=int(environment['KORIX_AGENT_MAX_STEPS'])
 except (KeyError,ValueError):raise ValueError('explicit controller deadline/steps required') from None
 if not math.isfinite(seconds) or not 0<seconds<=1800 or not 1<=steps<=10000:raise ValueError('bounded explicit controller controls required')
 return {'supervisor_seconds':seconds,'client_seconds':seconds,'profile':profile}
def launch_args(entry,environment,family):
 limits=controls(environment,family);entry=list(entry)
 positions=[i+1 for i,arg in enumerate(entry) if arg=='--timeout']
 if len(positions)!=2:raise ValueError('fixed supervisor/client deadline pair required')
 entry[positions[0]]=str(limits['supervisor_seconds']);entry[positions[1]]=str(limits['client_seconds'])
 cap=environment.get('KORIX_MODEL_MAX_TOKENS')
 if not isinstance(cap,str) or not cap.isdigit() or not 1<=int(cap)<=65536:raise ValueError('explicit controller reply cap required')
 entry[entry.index('--opencode-max-tokens')+1]=cap
 return entry
