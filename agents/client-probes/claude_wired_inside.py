import hashlib,json,os,pathlib,socket,subprocess,threading
assert not ({line.split(':')[0].strip() for line in pathlib.Path('/proc/net/dev').read_text().splitlines()[2:]}-{'lo'})
root=pathlib.Path('/tmp/run');root.mkdir();tools=[{'name':'submit','description':'Submit to independent grading','inputSchema':{'type':'object','properties':{},'additionalProperties':False}}];(root/'tools.json').write_text(json.dumps(tools));calls=[]
# Invocation requires a fresh isolated network namespace and pinned binary.
assert hashlib.sha256(pathlib.Path('/app/claude').read_bytes()).hexdigest()=='4487042b4c4f5d88d4568f68ae98aae0b1ffae58864cf57fb868641bc5f84594'
assert len(pathlib.Path('/proc/net/route').read_text().splitlines())<=1
# stdin/stdout controller fixture, no real model/provider access.
command=['/usr/bin/python3','-m','korix_adapter.supervisor','--timeout','25','--claude-catalog',str(root/'tools.json'),'--controller-generation','--opencode-max-tokens','32000','--anthropic-native','--','/usr/bin/python3','-m','korix_adapter.claude_launch','--binary','/app/claude','--sha256','4487042b4c4f5d88d4568f68ae98aae0b1ffae58864cf57fb868641bc5f84594','--catalog',str(root/'tools.json'),'--max-turns','3']
env={'PATH':'/usr/bin:/bin','PYTHONPATH':'/app/modules','TMPDIR':'/tmp','KORIX_NATIVE_ENVELOPE':'full-client','KORIX_MODEL_MAX_TOKENS':'32000','KORIX_AGENT_SECONDS':'25','KORIX_ANTHROPIC_MODEL':'anthropic/claude-sonnet-4','KORIX_ANTHROPIC_BETA':'claude-code-20250219,interleaved-thinking-2025-05-14,context-management-2025-06-27,thinking-token-count-2026-05-13,thinking-display-updates-2026-08-18','KORIX_ANTHROPIC_QUERY':'beta=true','KORIX_ANTHROPIC_VERSION':'2023-06-01','KORIX_TASK':'Use the available tool to complete the local scripted task.'}
p=subprocess.Popen(command,env=env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
for line in p.stdout:
 req=json.loads(line);calls.append(req)
 if req['tool']=='llm':
  e=json.loads(req['args']['anthropic']);body=json.loads(e['body']);n=sum(c['tool']=='llm' for c in calls);tool=n==1
  block={'type':'tool_use','id':'local-one','name':'mcp__korix__submit','input':{}} if tool else {'type':'text','text':''};delta={'type':'input_json_delta','partial_json':'{}'} if tool else {'type':'text_delta','text':'LOCAL SCRIPTED RESPONSE ONLY'}
  events=[{'type':'message_start','message':{'type':'message','id':'msg-local','role':'assistant','model':body['model'],'content':[],'stop_reason':None,'stop_sequence':None,'usage':{'input_tokens':100,'output_tokens':0}}},{'type':'content_block_start','index':0,'content_block':block},{'type':'content_block_delta','index':0,'delta':delta},{'type':'content_block_stop','index':0},{'type':'message_delta','delta':{'stop_reason':'tool_use' if tool else 'end_turn','stop_sequence':None},'usage':{'output_tokens':6}},{'type':'message_stop'}]
  result={'ok':True,'output':''.join('event: '+x['type']+'\ndata: '+json.dumps(x)+'\n\n' for x in events)}
 elif req=={'tool':'submit','args':{}}:result={'ok':True,'output':'submitted'}
 else:raise AssertionError(req)
 p.stdin.write(json.dumps(result)+'\n');p.stdin.flush()
error=p.stderr.read();code=p.wait(timeout=5);assert code==0,(code,error);assert [c['tool'] for c in calls]==['llm','llm','submit'],([c['tool'] for c in calls],error)
print('PASS actualofficialCLI newlywired supervisor/rawMessages/controller path, terminalsubmit deferred until both requests settled; no provider/model/Docker')
