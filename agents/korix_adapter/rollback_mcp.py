"""Explicit scoped environment change/rollback companion, not full Stratus."""
import argparse,json,sys
from .control import controller,load_bounded
from .rollback import EnvRollback
from .mcp import MCPServer

def catalog():
 return [{'name':'change','description':'Change an existing controller-visible environment value and journal confirmed readback. Container recreation can discard ephemeral files; controller policy remains final.','inputSchema':{'type':'object','properties':{'key':{'type':'string','maxLength':128},'value':{'type':'string','maxLength':4096}},'required':['key','value'],'additionalProperties':False}}, *[{'name':n,'description':d,'inputSchema':{'type':'object','properties':{},'additionalProperties':False}} for n,d in [('history','Count recorded changes without disclosing keys or values.'),('rollback','Restore only the last confirmed visible env change if current value has not drifted. Not source/data/workload rollback.')]]]
class Endpoint:
 def __init__(self,journal):self.journal=journal
 def call(self,name,args):
  try:return {'ok':True,'output':json.dumps(self.journal.call(name,args),separators=(',',':'))}
  except (ValueError,RuntimeError,OSError):return {'ok':False,'error':'Scoped journal refused or stopped. Do not retry unconfirmed effects.'}
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--socket',required=True);p.add_argument('--catalog',required=True);a=p.parse_args()
 with controller(a.socket) as channel:MCPServer(Endpoint(EnvRollback(channel,load_bounded(a.catalog))),catalog()).serve(sys.stdin,sys.stdout)
if __name__=='__main__':
 try:main()
 except (ValueError,RuntimeError,OSError):raise SystemExit('Scoped rollback companion stopped.')
