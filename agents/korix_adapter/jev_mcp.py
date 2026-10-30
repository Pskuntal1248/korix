"""Jev planning/review stdio MCP over the private budgeted controller socket.

A companion endpoint, not a standalone repair agent or TypeSafe API proxy.
"""
import argparse,json,sys
from .control import controller,load_bounded
from .jev_controller import JevController
from .mcp import MCPServer

def catalog():
 test={'type':'object','properties':{k:{'type':'string','minLength':1,'maxLength':n} for k,n in [('hypothesis',600),('command',1200),('supports_if',400),('rejects_if',400)]},'required':['hypothesis','command','supports_if','rejects_if'],'additionalProperties':False}
 return [
  {'name':'jev_plan','description':'Compare3-5 diagnostic tests using current scoped app status and visible evidence. Advice never executes proposed commands.','inputSchema':{'type':'object','properties':{'observations':{},'tests':{'type':'array','minItems':3,'maxItems':5,'items':test}},'required':['observations','tests'],'additionalProperties':False}},
  {'name':'jev_review_submit','description':'Review authored diagnosis/applied fix evidence and request scoped submission if supported. Acceptance is not independent success. Refusal requires replan.','inputSchema':{'type':'object','properties':{'stage':{'enum':['diagnosis','mitigation']},'observations':{},'diagnosis':{'type':'string'},'applied_action':{'type':'string'},'component':{'type':'string'},'cause':{'type':'string'}},'required':['stage','observations','diagnosis'],'additionalProperties':False}}]

class Endpoint:
 def __init__(self,jev):self.jev=jev;self.stopped=False
 def call(self,name,args):
  if self.stopped:raise RuntimeError('Jev endpoint stopped')
  try:
   result=self.jev.call(name,args)
   return {'ok':True,'output':json.dumps(result,separators=(',',':'),allow_nan=False)}
  except (ValueError,RuntimeError,OSError):
   # An ambiguous provider/submission outcome must not become an invitation to
   # continue through another call. Controller allowance remains final too.
   self.stopped=True
   return {'ok':False,'error':'Jev stopped after refused/invalid/unconfirmed operation; do not retry this endpoint.'}

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source',required=True);p.add_argument('--socket',required=True);p.add_argument('--scope',required=True);p.add_argument('--catalog',required=True);a=p.parse_args()
 with controller(a.socket) as channel:
  endpoint=Endpoint(JevController(a.source,channel,a.scope,load_bounded(a.catalog)))
  MCPServer(endpoint,catalog()).serve(sys.stdin,sys.stdout)
if __name__=='__main__':
 try:main()
 except (ValueError,RuntimeError,OSError):raise SystemExit('Jev MCP stopped: invalid or unavailable scoped controller.')
