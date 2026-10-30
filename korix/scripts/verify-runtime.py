#!/usr/bin/env python3
"""Run nonpaid runtime acceptance in the existing repository, only when requested.

Usage: python3 scripts/verify-runtime.py --real-docker
Starts trusted bundled fixture containers; can pull/build images and consume
local CPU/disk/network. Uses only local scripted providers, no real model keys.
No branch switch, install, paid inference, vendor account or broad Docker prune.
"""
import argparse,os,subprocess,sys,re
from pathlib import Path

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--real-docker',action='store_true')
 p.add_argument('--exclusive-experiment',action='store_true');p.add_argument('--accept-build-resource-limits',action='store_true')
 p.add_argument('--capacity-evidence');p.add_argument('--capacity-probe-image-id');p.add_argument('--confirm-capacity-readonly-helper',action='store_true');a=p.parse_args()
 if not a.real_docker:p.error('--real-docker required: this starts/builds disposable fixture containers')
 if not a.exclusive_experiment or not a.accept_build_resource_limits:p.error('positive bootstrap requires explicit exclusive experiment and accepted uncapped build/disk risks')
 evidence=bool(a.capacity_evidence) and not a.capacity_probe_image_id and not a.confirm_capacity_readonly_helper
 helper=not a.capacity_evidence and bool(re.fullmatch(r'sha256:[a-f0-9]{64}',a.capacity_probe_image_id or '')) and a.confirm_capacity_readonly_helper
 if not (evidence or helper):p.error('choose fresh capacity evidence OR immutable already-local image plus explicit readonly daemon-root helper consent')
 root=Path(__file__).resolve().parents[1]
 env=dict(os.environ)
 # Optional client and paid tests cannot be activated by ambient shell flags.
 for key in list(env):
  if key.startswith('KORIX_') or key.endswith(('_API_KEY','_AUTH_TOKEN','_ACCESS_TOKEN')) or key in {'ANTHROPIC_AUTH_TOKEN','CLAUDE_CODE_OAUTH_TOKEN','GITHUB_TOKEN','GH_TOKEN','GOFLAGS'}:env.pop(key,None)
 env['PYTHONDONTWRITEBYTECODE']='1'
 env['KORIX_LIVE_EXCLUSIVE_EXPERIMENT']='1';env['KORIX_LIVE_ACCEPT_BUILD_RESOURCE_LIMITS']='1'
 if evidence:env['KORIX_LIVE_CAPACITY_EVIDENCE']=str(Path(a.capacity_evidence).absolute())
 else:
  env['KORIX_LIVE_CAPACITY_PROBE_IMAGE_ID']=a.capacity_probe_image_id
  env['KORIX_LIVE_CONFIRM_CAPACITY_READONLY_HELPER']='1'
 def run(*args):subprocess.run(args,cwd=root,env=env,check=True)
 run('git','diff','--check')
 run('docker','info','--format','{{.ServerVersion}}')
 print('Running real Docker fixtures with local scripted providers only. Not model-quality or billing acceptance.',flush=True)
 run('go','test','-tags','dockerlive','-count=1','-timeout','20m','-v','-run','^TestLive(Backend|ConfigFault|Native|BootstrapBaselineCLI)', './internal/dockerbackend','./cmd/korix')
 print('Selected real-Docker checks passed. This does not validate proprietary/hosted clients, real providers, paid billing, or all15 client integrations.',flush=True)
if __name__=='__main__':
 try:main()
 except (OSError,subprocess.CalledProcessError) as e:raise SystemExit('Runtime verification stopped. Inspect the failed check and labeled fixture cleanup; do not treat it as passed.') from None
