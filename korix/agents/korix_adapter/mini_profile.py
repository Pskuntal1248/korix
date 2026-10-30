"""Explicit running mini-sre stage controls; never raises controller allowance."""
import math

def controls(environment):
 if environment.get('KORIX_PRODUCT_PROFILE','')=='':
  return {'command_cap':8,'wrap_up_calls':0,'seconds':20.0,'profile':'legacy-local-port'}
 if environment.get('KORIX_PRODUCT_PROFILE')!='sregym-mini-sre':raise ValueError('mapped product profile required')
 try:steps=int(environment['KORIX_AGENT_MAX_STEPS']);seconds=float(environment['KORIX_AGENT_SECONDS'])
 except (KeyError,ValueError):raise ValueError('explicit controller product bounds required') from None
 if str(steps)!=environment['KORIX_AGENT_MAX_STEPS'] or not 1<=steps<=10000 or not math.isfinite(seconds) or not 0<seconds<=1800:raise ValueError('bounded mini-sre product stage required')
 # Upstream profile has80 commands+3 wrap-up model calls. Those are ceilings,
 # not extra allowance: controller phases, deadline, calls/tokens/dollars win.
 return {'command_cap':min(80,steps),'wrap_up_calls':3,'seconds':seconds,'profile':'sregym-mini-sre'}


def model_transport_seconds(environment):
 # Pinned ApiBackend defaults:600s read timeout+60s hard wallclock buffer.
 # The private socket must not silently impose the legacy30s model limit.
 if environment.get('KORIX_PRODUCT_PROFILE')=='sregym-mini-sre':
  limits=controls(environment)
  return min(665.,limits['seconds']+5.)
 return 30.
