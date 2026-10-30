"""Controller-declared scripted and automatic-submission negative controls.

These are not autonomous agents. Independent controller grading is final.
No model, shell, network endpoint selection or hidden oracle is available here.
"""
import argparse
from contextlib import contextmanager
import json
import os
import socket
import stat
import sys
from .channel import Channel
from .chat_bridge import strict_json

# Exclude generic shell/files and all model transport from controls. Each action
# must also exist in the fixed native catalog and pass controller policy.
CONTROL_TOOLS={'app_metrics','app_status','logs','http_get','service_http_get','get_env','set_env','set_service_env',
 'set_service_config','service_status','service_metrics','service_logs',
 'restart_app','restart_service','reconnect_service','restore_service_cpu',
 'postgres_lock_status','release_postgres_lock','restore_sqlite_backup',
 'replay_acknowledged_work','read_source','write_source','rebuild_app',
 'submit_diagnosis','submit'}

@contextmanager
def controller(path):
    info=os.lstat(path)
    if not stat.S_ISSOCK(info.st_mode) or info.st_uid!=os.getuid() or info.st_mode & 0o077:
        raise ValueError('private owned controller socket required')
    with socket.socket(socket.AF_UNIX,socket.SOCK_STREAM) as connection:
        from .mini_profile import model_transport_seconds
        connection.settimeout(model_transport_seconds(os.environ))
        connection.connect(path)
        with connection.makefile('r',encoding='utf-8') as reader,connection.makefile('w',encoding='utf-8') as writer:
            yield Channel(reader,writer)

def load_bounded(path):
    # The immutable image/entrypoint chooses this path, never task text/output.
    with open(path,encoding='utf-8') as stream:
        raw=stream.read(65537)
    if len(raw.encode())>65536:
        raise ValueError('bounded control input required')
    return strict_json(raw)

def validate_script(script,catalog):
    if not isinstance(catalog,list) or not 1<=len(catalog)<=64:
        raise ValueError('fixed control catalog required')
    allowed=set()
    for tool in catalog:
        if not isinstance(tool,dict) or not isinstance(tool.get('name'),str) or tool['name'] in allowed:
            raise ValueError('invalid control catalog')
        allowed.add(tool['name'])
    if not isinstance(script,list) or not 1<=len(script)<=64:
        raise ValueError('bounded nonempty control script required')
    for index,action in enumerate(script):
        if not isinstance(action,dict) or set(action)!={'tool','args'} or not isinstance(action['tool'],str) or action['tool'] not in CONTROL_TOOLS & allowed or not isinstance(action['args'],dict) or any(not isinstance(value,str) for value in action['args'].values()):
            raise ValueError('action outside fixed control catalog')
        if action['tool']=='submit' and (index!=len(script)-1 or action['args']):
            raise ValueError('one final empty repair submission required')
    if script[-1]['tool']!='submit':
        raise ValueError('final independent evaluation submission required')
    return script

def negative_script(catalog):
    if not isinstance(catalog,list):
        raise ValueError('fixed control catalog required')
    names={tool.get('name') for tool in catalog if isinstance(tool,dict)}
    # Explicitly incorrect/unknown diagnosis is a negative control, not a claim
    # that the problem was diagnosed. Never inspect hidden truth to fill it.
    script=[]
    if 'submit_diagnosis' in names:
        script.append({'tool':'submit_diagnosis','args':{'component':'unknown','cause':'unknown'}})
    script.append({'tool':'submit','args':{}})
    return validate_script(script,catalog)

def run(channel,script):
    for action in script:
        result=channel.call(action['tool'],action['args'])
        if not result['ok']:
            raise RuntimeError('control action refused; stop without claiming repair')
    # Accepted submission requests grading. It is not a passing verdict.
    return {'control':'scripted','submitted':True,'repair_passed':None}

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--catalog',required=True)
    parser.add_argument('--script')
    parser.add_argument('--autosubmit-negative',action='store_true')
    args=parser.parse_args()
    if bool(args.script)==args.autosubmit_negative:
        raise ValueError('choose scripted or automatic negative control')
    catalog=load_bounded(args.catalog)
    script=negative_script(catalog) if args.autosubmit_negative else validate_script(load_bounded(args.script),catalog)
    path=os.environ.get('KORIX_CONTROLLER_SOCKET')
    if not path:
        raise ValueError('private supervised controller transport required')
    with controller(path) as channel:
        result=run(channel,script)
    if args.autosubmit_negative:
        result['control']='autosubmit-negative'
    print(json.dumps(result,separators=(',',':')))

if __name__=='__main__':
    try:main()
    except (ValueError,RuntimeError,OSError):
        print('Korix control stopped: invalid input or refused controller action.',file=sys.stderr)
        raise SystemExit(3)
