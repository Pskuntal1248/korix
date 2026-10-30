"""SREGym-grounded product planning profiles, not permission to run/spend.

No universal token/call allowance exists upstream. These profiles preserve
observed per-family controls and require independent aggregate financial input.
They never modify scenario files, launch clients, infer credits or settle usage.
"""
import copy

PIN='ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d'
PROFILES={
 'mini_sre':{'agent_seconds':1800,'command_cap':80,'wrap_up_calls':3,'command_seconds':60,'diagnosis_share':2/3,'reply_token_cap':65536,'api_seconds':600,'api_hard_seconds':660,'source':['clients/mini_sre/driver.py','clients/mini_sre/backends.py']},
 'stratus':{'agent_seconds':1800,'diagnosis_steps':20,'mitigation_steps':20,'rollback_steps':20,'mitigation_retry_attempts':10,'retry_mode':'validate','reply_token_cap':None,'source':['clients/stratus/configs/diagnosis_agent_config.yaml','clients/stratus/configs/mitigation_agent_config.yaml','clients/stratus/configs/rollback_agent_config.yaml','main.py']},
 'jev':{'agent_seconds':1800,'evaluator_calls':40,'call_seconds':30,'request_bytes':65536,'response_bytes':131072,'http_attempts_per_evaluation':2,'ambiguous_timeout_retry':False,'reply_token_cap':None,'source':['clients/jev/client.py','main.py']},
 'cloudthinker':{'agent_seconds':1800,'turn_seconds':900,'approval_cap':8,'resume_retries':9,'fresh_turn_retries':2,'reply_token_cap':None,'source':['clients/cloudthinker/driver.py','main.py']},
}
for family in ['autosubmit','claudecode','claudecode_radar','codex','copilot','cursor','demo','geminicli','harness','opencode','tierzero']:
 PROFILES[family]={'agent_seconds':1800,'reply_token_cap':None,'source':['main.py'],'note':'No uniform shared token/call budget established by targeted wrapper review; vendor/host controls need separate mapping.'}

# These wrappers wait on their child without an inner per-call/token budget.
# Their300s ready-stage waits are not the experiment's model-call deadline.
for family in ['codex','copilot','geminicli','opencode']:
 PROFILES[family].update(source=['main.py',f'clients/{family}/driver.py',f'clients/{family}/{family}_agent.py'],ready_stage_wait_seconds=300,wrapper_child_timeout=None,wrapper_reply_token_cap=None,wrapper_model_call_cap=None,note='Pinned wrapper process.wait has no timeout; outer runner owns1800s attempt. Ready-stage300s is not model inference timeout. Vendor behavior and controller caps remain separate.')


def plan(family,aggregate,model_context_tokens,reply_token_cap=None):
 if family not in PROFILES:raise ValueError('known client family required')
 required={'max_usd','max_calls','max_tokens','max_steps','max_seconds'}
 if not isinstance(aggregate,dict) or set(aggregate)!=required:raise ValueError('explicit complete aggregate allowance required')
 import math
 for key,value in aggregate.items():
  if key=='max_usd':
   if type(value) not in (int,float) or not math.isfinite(value) or value<=0:raise ValueError('explicit finite positive dollar cap required')
  elif type(value) is not int or not 1<=value<=2**31-1:raise ValueError('positive finite aggregate bounds required')
 if type(model_context_tokens) is not int or not 1<=model_context_tokens<=2**31-1:raise ValueError('verified model context limit required')
 profile=copy.deepcopy(PROFILES[family]);reply=reply_token_cap if reply_token_cap is not None else profile['reply_token_cap']
 if type(reply) is not int or not 1<=reply<=65536:raise ValueError('explicit reviewed reply limit required when upstream supplies none')
 if reply>=model_context_tokens:raise ValueError('reply leaves no input context')
 # This is a plan, not authority or a promise it can fund a full stage/profile.
 # Inference reservation must include exact serialized prompt+schemas+wrapper.
 return {'family':family,'upstream_pin':PIN,'profile':profile,'aggregate':copy.deepcopy(aggregate),'reply_token_cap':reply,'input_context_tokens':model_context_tokens-reply,'can_execute':False,'spending_approval':None,'account_authority':None,'constraints':['reserve exact worst-case input and reply before EVERY inference including helpers/preflight/retries','shared aggregate allowance spans all stages and fresh attempts','unknown billing closes allowance and forbids retry/restart effects','profile limits never silently raise dollar/token/call/time allowance','exact model context and affordability must pass again for each serialized request'],'differences':['no unaccounted helper/title/summarizer calls','no forced submission at step exhaustion','no blind retry on ambiguous billing']}


def main():
 import argparse,json
 from pathlib import Path
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--family',choices=sorted(PROFILES),required=True);p.add_argument('--aggregate',required=True);p.add_argument('--model-context-tokens',type=int,required=True);p.add_argument('--reply-token-cap',type=int);a=p.parse_args()
 source=Path(a.aggregate)
 if source.is_symlink() or not source.is_file() or source.stat().st_size>8192:raise ValueError('bounded explicit aggregate file required')
 from .chat_bridge import strict_json
 print(json.dumps(plan(a.family,strict_json(source.read_text()),a.model_context_tokens,a.reply_token_cap),indent=2))
if __name__=='__main__':main()
