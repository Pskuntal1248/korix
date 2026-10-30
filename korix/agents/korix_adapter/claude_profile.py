"""Explicit Claude container runtime bounds; not a spending grant."""
import math
def launch_args(entry,environment):
 if environment.get('KORIX_PRODUCT_PROFILE')!='sregym-claudecode' or environment.get('KORIX_NATIVE_ENVELOPE')!='full-client':raise ValueError('explicit Claude native product route required')
 try:seconds=float(environment['KORIX_AGENT_SECONDS']);reply=int(environment['KORIX_MODEL_MAX_TOKENS']);steps=int(environment['KORIX_AGENT_MAX_STEPS'])
 except (KeyError,ValueError):raise ValueError('controller bounds required') from None
 if not math.isfinite(seconds) or not 0<seconds<=1800 or not 1<=reply<=65536 or not 1<=steps<=10000:raise ValueError('bounded controller policy required')
 entry=list(entry);entry[entry.index('--timeout')+1]=str(seconds);entry[entry.index('--opencode-max-tokens')+1]=str(reply)
 return entry
