"""Documented Messages protocol fixture, NOT the actual Claude Code client."""
import json,os,urllib.request
from korix_adapter.control import controller,load_bounded
catalog=load_bounded(os.environ['KORIX_CLAUDE_FIXTURE_CATALOG'])
request={'model':'korix-controller','max_tokens':1024,'system':'documented Messages protocol fixture','messages':[{'role':'user','content':os.environ['KORIX_TASK']}],'tools':[{'name':'mcp__korix__'+t['name'],'description':t['description'],'input_schema':t['inputSchema']} for t in catalog],'stream':True,'tool_choice':{'type':'auto','disable_parallel_tool_use':True}}
with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
 for _ in range(8):
  req=urllib.request.Request(os.environ['KORIX_CHAT_BASE_URL']+'/messages',data=json.dumps(request).encode(),headers={'Content-Type':'application/json'})
  with urllib.request.urlopen(req,timeout=10) as response:raw=response.read().decode()
  events=[json.loads(line[6:]) for line in raw.splitlines() if line.startswith('data: ')]
  if any('usage' in e for e in events):raise RuntimeError('invented usage')
  block=next(e['content_block'] for e in events if e['type']=='content_block_start');args=''.join(e['delta']['partial_json'] for e in events if e['type']=='content_block_delta')
  block['input']=json.loads(args)
  if not block['name'].startswith('mcp__korix__'):raise RuntimeError('unknown alias')
  name=block['name'][len('mcp__korix__'):]
  result=channel.call(name,block['input'])
  if not result['ok']:raise RuntimeError('tool refused')
  if name=='submit':break
  request['messages'] += [{'role':'assistant','content':[block]},{'role':'user','content':[{'type':'tool_result','tool_use_id':block['id'],'content':result.get('output','')}]}]
 else:raise RuntimeError('no fixture submit')
