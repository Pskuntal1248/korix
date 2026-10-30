"""Bounded interactive native demo, not upstream kubectl/wire compatibility.

Controller-fixed action JSON and a private trigger directory replace arbitrary
shell commands. Real upstream parse/legacy stage functions are hash-verified and
loaded in isolation; trigger execution is Korix's bounded native implementation.
"""
import argparse,ast,hashlib,json,os,stat,time
from pathlib import Path
from .control import controller,load_bounded,validate_script
from .native import catalog_names

SOURCE_HASH='01125ebef41a99183188f7bcc4f563979ed207ae56dfd12ed0d61b59dd7f3be3'
LICENSE_HASH='c71e7a54574335adc1d33786d46f69350561ad2645444c4a99faea0fde56cfb2'

def upstream_parsers(root):
 root=Path(root).absolute()
 for rel,digest in [('clients/demo/driver.py',SOURCE_HASH),('LICENSE.txt',LICENSE_HASH)]:
  p=root/rel
  if any(parent.is_symlink() for parent in [p,*p.parents]) or not p.is_file() or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:raise ValueError('exact reviewed upstream demo source required')
 tree=ast.parse((root/'clients/demo/driver.py').read_text())
 names={'parse_submit_command','resolve_demo_submission_stage'}
 nodes=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name in names]
 if len(nodes)!=2:raise ValueError('missing pinned demo parser')
 scope={'ast':ast}
 exec(compile(ast.Module(body=nodes,type_ignores=[]),'pinned-demo-parsers','exec'),scope)
 return scope['parse_submit_command'],scope['resolve_demo_submission_stage']

def private_triggers(path):
 path=Path(path).absolute()
 if any(p.is_symlink() for p in [path,*path.parents]):raise ValueError('real trigger directory required')
 info=path.stat()
 if not stat.S_ISDIR(info.st_mode) or info.st_uid!=os.getuid() or info.st_mode&0o077:raise ValueError('private owned trigger directory required')
 return path

def consume_trigger(directory):
 # Same priority as upstream: quit, skip, next. Never follow a trigger symlink.
 for name in ['quit','skip','next']:
  p=directory/name
  try:info=p.lstat()
  except FileNotFoundError:continue
  if not stat.S_ISREG(info.st_mode) or info.st_uid!=os.getuid() or info.st_size!=0 or info.st_mode&0o077:raise ValueError('private empty regular trigger required')
  p.unlink();return name
 return None

def run(channel,actions,triggers,max_seconds=60,clock=time.monotonic,pause=time.sleep,on_wait=None):
 if type(max_seconds) is not int or not 1<=max_seconds<=300:raise ValueError('bounded demo deadline required')
 directory=private_triggers(triggers)
 if any((directory/n).exists() or (directory/n).is_symlink() for n in ['quit','skip','next']):raise ValueError('fresh trigger directory required')
 deadline=clock()+max_seconds;executed=skipped=0
 for index,action in enumerate(actions):
  if on_wait:on_wait(index)
  while True:
   if clock()>=deadline:raise RuntimeError('demo deadline reached')
   trigger=consume_trigger(directory)
   if trigger:break
   pause(min(.05,max(0,deadline-clock())))
  if trigger=='quit':return {'control':'interactive-native-demo','submitted':False,'quit':True,'executed':executed,'skipped':skipped,'repair_passed':None}
  if trigger=='skip':skipped+=1;continue
  result=channel.call(action['tool'],action['args'])
  if not result['ok']:raise RuntimeError('demo controller refusal; no next action')
  executed+=1
  if action['tool']=='submit':return {'control':'interactive-native-demo','submitted':True,'quit':False,'executed':executed,'skipped':skipped,'repair_passed':None}
 return {'control':'interactive-native-demo','submitted':False,'quit':False,'executed':executed,'skipped':skipped,'repair_passed':None}

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['catalog','script','triggers']:p.add_argument('--'+key,required=True)
 p.add_argument('--max-seconds',type=int,default=60);a=p.parse_args()
 tools=load_bounded(a.catalog);catalog_names(tools);actions=validate_script(load_bounded(a.script),tools)
 with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
  result=run(channel,actions,a.triggers,a.max_seconds,on_wait=lambda i:print(json.dumps({'waiting_for_trigger':i+1}),flush=True))
 print(json.dumps(result,separators=(',',':')))
if __name__=='__main__':main()
