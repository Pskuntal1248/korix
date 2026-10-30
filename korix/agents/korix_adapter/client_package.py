"""Prepare selected native client offline. Stratus is default, never fallback.

No provider calls, credentials or spend permission. Prepared contexts must run
under the controller; model route and owner allowance are separate configuration.
"""
import argparse
from .control import load_bounded
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--agent',choices=['stratus','claudecode'],default='stratus');p.add_argument('--config',required=True);a=p.parse_args();config=load_bounded(a.config)
 if not isinstance(config,dict):raise ValueError('explicit offline build object required')
 if a.agent=='stratus':
  from .stratus_package import prepare
  if config.get('actual_driver') is not True or config.get('validate_retry') is not True:raise ValueError('default Stratus requires actual driver workflow, not basegraph substitution')
 else:
  from .claude_package import prepare
 prepare(**config)
 print('Offline '+a.agent+' context prepared. No Docker/provider call or financial allowance created.')
if __name__=='__main__':main()
