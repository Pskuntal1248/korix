"""Explicit Stratus base-graph controls, not full driver/retry parity."""
import math

def controls(environment,configured_steps=20,configured_seconds=1800):
 if type(configured_steps) is not int or not 1<=configured_steps<=64 or type(configured_seconds) is not int or not 1<=configured_seconds<=1800:raise ValueError('bounded explicit graph configuration required')
 profile=environment.get('KORIX_PRODUCT_PROFILE','')
 if not profile:return {'steps':configured_steps,'seconds':configured_seconds,'profile':'legacy-basegraph'}
 if profile!='sregym-stratus':raise ValueError('mapped Stratus product profile required')
 try:steps=int(environment['KORIX_AGENT_MAX_STEPS']);seconds=float(environment['KORIX_AGENT_SECONDS'])
 except (KeyError,ValueError):raise ValueError('explicit controller graph limits required') from None
 if not 1<=steps<=10000 or not math.isfinite(seconds) or not 0<seconds<=1800:raise ValueError('bounded controller graph limits required')
 return {'steps':min(20,configured_steps,steps),'seconds':min(configured_seconds,seconds),'profile':profile}
