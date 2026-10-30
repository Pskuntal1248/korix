"""Dependency-free native-tool reference agent over the private controller.

Not mini-sre, Stratus or another vendor client. No provider credentials, shell,
HTTP provider route, evaluator or reset endpoint. Controller budgets are final.
"""
import argparse
import json
import os
import sys
import time
from .chat_bridge import strict_json
from .control import controller,load_bounded

class History:
    def __init__(self,task):
        if not isinstance(task,str) or not task or len(task.encode())>16384:
            raise ValueError('bounded full task required')
        self.initial={'role':'user','content':task}
        self.pairs=[]
        self.diagnosis_id=None
        self.dropped=0
    def messages(self):
        def current():return [self.initial]+[message for pair in self.pairs for message in pair]
        while len(current())>31 or len(json.dumps(current(),separators=(',',':')).encode())>32768:
            if not self.pairs:
                raise ValueError('task cannot fit native history')
            removable=next((index for index,pair in enumerate(self.pairs) if pair[0]['tool_calls'][0]['id']!=self.diagnosis_id),None)
            if removable is None:
                raise ValueError('task and diagnosis cannot fit native history')
            self.pairs.pop(removable)
            self.dropped+=1
        return current()
    def append(self,message,output):
        if not isinstance(output,str):
            raise ValueError('text controller result required')
        # Preserve tool-call/result pairs atomically. Never truncate task or
        # invent a model summary. Old complete observations may be evicted.
        result={'role':'tool','content':output,'tool_call_id':message['tool_calls'][0]['id']}
        if len(output.encode())>16384:
            raise ValueError('controller result exceeds native message bound')
        if message['tool_calls'][0]['function']['name']=='submit_diagnosis':
            if self.diagnosis_id is not None:
                raise ValueError('diagnosis already retained')
            self.diagnosis_id=message['tool_calls'][0]['id']
        self.pairs.append((message,result))


def catalog_names(catalog):
    if not isinstance(catalog,list) or not 1<=len(catalog)<=64:
        raise ValueError('bounded fixed native catalog required')
    names=set()
    for tool in catalog:
        if not isinstance(tool,dict) or set(tool)!={'name','description','inputSchema'} or not isinstance(tool['name'],str) or not tool['name'] or tool['name'] in names or tool['name'] in {'llm','shell','write_file'} or not isinstance(tool['inputSchema'],dict) or not isinstance(tool['description'],str):
            raise ValueError('native controller catalog required')
        names.add(tool['name'])
    if 'submit' not in names:
        raise ValueError('independent submission tool required')
    return names

def run(channel,task,catalog,max_steps=64,max_seconds=300,clock=time.monotonic):
    names=catalog_names(catalog)
    if not 1<=max_steps<=100 or not 0<max_seconds<=3600:
        raise ValueError('bounded native loop required')
    history=History(task)
    started=clock()
    seen=set()
    for _ in range(max_steps):
        if clock()-started>=max_seconds:
            raise RuntimeError('reference loop deadline reached')
        result=channel.call('llm',{'messages':json.dumps(history.messages(),separators=(',',':'))})
        if not result['ok']:
            raise RuntimeError('controller model refused; stop without retry')
        message=strict_json(result.get('output',''))
        if not isinstance(message,dict) or message.get('role')!='assistant' or not isinstance(message.get('content'),(str,type(None))) or not isinstance(message.get('tool_calls'),list) or len(message['tool_calls'])!=1:
            raise ValueError('single native tool response required')
        call=message['tool_calls'][0]
        if not isinstance(call,dict) or set(call)!={'id','type','function'} or call['type']!='function' or not isinstance(call['id'],str) or not 1<=len(call['id'])<=128 or call['id'] in seen:
            raise ValueError('unique bounded native tool call required')
        function=call['function']
        if not isinstance(function,dict) or set(function)!={'name','arguments'} or not isinstance(function.get('name'),str) or function.get('name') not in names or not isinstance(function.get('arguments'),str):
            raise ValueError('tool outside fixed native catalog')
        args=strict_json(function['arguments'])
        if not isinstance(args,dict) or any(not isinstance(value,str) for value in args.values()):
            raise ValueError('native string arguments required')
        # Recheck local deadline before a mutation after slow inference.
        # The authoritative controller deadline also bounds in-flight effects.
        if clock()-started>=max_seconds:
            raise RuntimeError('reference loop deadline reached')
        seen.add(call['id'])
        response=channel.call(function['name'],args)
        if not response['ok']:
            raise RuntimeError('controller action refused; stop without claiming repair')
        if function['name']=='submit':
            return {'agent':'korix-native-reference','submitted':True,'repair_passed':None,'dropped_history_pairs':history.dropped}
        message['content']=message.get('content') or ''
        history.append(message,response.get('output',''))
    raise RuntimeError('reference loop step bound reached')

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--catalog',required=True)
    parser.add_argument('--max-steps',type=int,default=64)
    parser.add_argument('--max-seconds',type=float,default=300)
    args=parser.parse_args()
    path=os.environ.get('KORIX_CONTROLLER_SOCKET')
    if not path:
        raise ValueError('private supervised controller required')
    catalog=load_bounded(args.catalog)
    with controller(path) as channel:
        result=run(channel,os.environ.get('KORIX_TASK'),catalog,args.max_steps,args.max_seconds)
    print(json.dumps(result,separators=(',',':')))

if __name__=='__main__':
    try:main()
    except (ValueError,TypeError,KeyError,RuntimeError,OSError):
        print('Korix native reference stopped: invalid/refused response or bound reached.',file=sys.stderr)
        raise SystemExit(3)
