"""Pinned offline Copilot launcher, with explicit controller-generation mode.

No account, GitHub service, client telemetry or runtime installation. The outer
controller supplies isolation, private transport, budget and independent grading.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit
from .control import load_bounded
from .native import catalog_names

BINARY_SHA256='3bd8bdc75670d7b4ec445725f6a5b9af66ee7ec49e6194646e4a40a0bc09091c'
BINARY_BYTES=198511424


def run(binary,catalog_file,timeout=300,controller_generation=False):
    if not controller_generation:
        raise ValueError('explicit controller generation override required')
    path=Path(binary)
    if not path.is_absolute() or path.is_symlink() or not path.is_file() or path.stat().st_size!=BINARY_BYTES or not 0<timeout<=3600:
        raise ValueError('pinned binary and bounded deadline required')
    with path.open('rb') as stream:
        digest=hashlib.sha256()
        for data in iter(lambda:stream.read(1024*1024),b''):digest.update(data)
    if digest.hexdigest()!=BINARY_SHA256:raise ValueError('client hash mismatch')
    task=os.environ.get('KORIX_TASK','')
    if not task or len(task.encode())>8192:raise ValueError('complete bounded task required')
    cap=int(os.environ['KORIX_MODEL_MAX_TOKENS'])
    if not 1<=cap<=65536:raise ValueError('reply cap required')
    base=os.environ['KORIX_CHAT_BASE_URL'];url=urlsplit(base)
    if url.scheme!='http' or url.hostname!='127.0.0.1' or not url.port or url.username or url.password or url.path!='/v1' or url.query or url.fragment:
        raise ValueError('fixed local bridge required')
    catalog=load_bounded(catalog_file);catalog_names(catalog)
    root=str(Path(__file__).resolve().parents[1])
    with tempfile.TemporaryDirectory(prefix='korix-copilot-') as home:
        env={'PATH':'/usr/bin:/bin','HOME':home,'COPILOT_HOME':home,'TMPDIR':home,
             'COPILOT_OFFLINE':'true','COPILOT_PROVIDER_BASE_URL':base,
             'COPILOT_PROVIDER_TYPE':'openai','COPILOT_PROVIDER_WIRE_API':'completions',
             'COPILOT_PROVIDER_MODEL_ID':'gpt-4.1','COPILOT_PROVIDER_WIRE_MODEL':'korix-controller',
             'COPILOT_PROVIDER_MAX_PROMPT_TOKENS':'32768',
             'COPILOT_PROVIDER_MAX_OUTPUT_TOKENS':str(cap),'NO_COLOR':'1','USE_TGREP':'false'}
        version=subprocess.run([binary,'--version'],env={'PATH':'/usr/bin:/bin','HOME':home,'TMPDIR':home},capture_output=True,text=True,check=True,timeout=5).stdout.splitlines()[0]
        if version!='GitHub Copilot CLI 1.0.105.':raise ValueError('pinned version required')
        mcp={'mcpServers':{'korix':{'type':'stdio','command':sys.executable,'args':['-m','korix_adapter','--socket',os.environ['KORIX_CONTROLLER_SOCKET'],'--catalog',str(Path(catalog_file).resolve())],'env':{'PYTHONPATH':root},'tools':['*']}}}
        args=[binary,'--no-auto-update','--disable-client-telemetry','--no-custom-instructions','--disable-builtin-mcps','--no-ask-user','--no-experimental','--no-bash-env','--disallow-temp-dir','--sync-session=off','--additional-mcp-config',json.dumps(mcp),'--available-tools='+','.join('korix-'+t['name'] for t in catalog)]
        args+=['--allow-tool=korix('+t['name']+')' for t in catalog]
        args+=['--output-format','json','--model','gpt-4.1','-p',task]
        return subprocess.run(args,env=env,cwd=home,stdin=subprocess.DEVNULL,timeout=timeout).returncode


def main():
    p=argparse.ArgumentParser();p.add_argument('--binary',required=True);p.add_argument('--catalog',required=True);p.add_argument('--timeout',type=float,default=300);p.add_argument('--controller-generation',action='store_true');a=p.parse_args()
    return run(a.binary,a.catalog,a.timeout,a.controller_generation)

if __name__=='__main__':
    try:raise SystemExit(main())
    except (ValueError,KeyError,OSError,subprocess.SubprocessError):
        raise SystemExit('Pinned Copilot stopped: invalid/refused controller or client configuration.')
