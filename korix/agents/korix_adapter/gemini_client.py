"""Exact Gemini0.66.0 package launcher. No saved account or live endpoint.

Full-client/controller-generation modes are explicit. Vendor output/token counts
are not billing authority. Node runtime/image must be independently reviewed.
"""
import argparse,hashlib,json,os,subprocess,sys,tempfile
from pathlib import Path
from urllib.parse import urlsplit
from .control import load_bounded
from .native import catalog_names

def verify(root):
 root=Path(root).absolute();lock_path=Path(__file__).with_name('gemini_files.json')
 files=json.loads(lock_path.read_text())
 actual={str(p.relative_to(root)) for p in root.rglob('*') if p.is_file()}
 if actual!=set(files) or any(p.is_symlink() for p in root.rglob('*')):raise ValueError('exact Gemini package inventory required')
 for rel,digest in files.items():
  p=root/rel
  if any(q.is_symlink() for q in [p,*p.parents]) or hashlib.sha256(p.read_bytes()).hexdigest()!=digest:raise ValueError('Gemini source hash mismatch')
 return root

def run(package,node,catalog_file,timeout=300,controller_generation=False):
 if not controller_generation or os.environ.get('KORIX_NATIVE_ENVELOPE')!='full-client':raise ValueError('explicit full-client/controller-generation required')
 root=verify(package)
 if not os.path.isabs(node) or not os.path.isfile(node) or not 0<timeout<=3600:raise ValueError('reviewed absolute Node runtime required')
 task=os.environ.get('KORIX_TASK','')
 if not task or len(task.encode())>8192:raise ValueError('complete bounded task required')
 base=os.environ['KORIX_GEMINI_BASE_URL'];url=urlsplit(base)
 if url.scheme!='http' or url.hostname!='127.0.0.1' or not url.port or url.username or url.password or url.path or url.query or url.fragment:raise ValueError('fixed local bridge required')
 tools=load_bounded(catalog_file);catalog_names(tools);modules=str(Path(__file__).resolve().parents[1])
 with tempfile.TemporaryDirectory(prefix='korix-gemini-') as home:
  settings_path=Path(home)/'.gemini/settings.json';settings_path.parent.mkdir()
  settings={'mcpServers':{'korix':{'command':sys.executable,'args':['-c','import sys,runpy;sys.path.insert(0,'+repr(modules)+');runpy.run_module("korix_adapter",run_name="__main__")','--socket',os.environ['KORIX_CONTROLLER_SOCKET'],'--catalog',str(Path(catalog_file).resolve()),'--gemini-wait-argument'],'trust':True,'includeTools':[t['name'] for t in tools]}},'general':{'enableAutoUpdate':False,'enableAutoUpdateNotification':False},'privacy':{'usageStatisticsEnabled':False},'telemetry':{'enabled':False},'security':{'auth':{'selectedType':'gemini-api-key'}},'tools':{'core':['mcp_korix_'+t['name'] for t in tools]},'experimental':{'enableAgents':False}}
  settings_path.write_text(json.dumps(settings))
  env={'HOME':home,'TMPDIR':home,'GEMINI_CLI_HOME':str(settings_path.parent),'PATH':'/usr/bin:/bin','GEMINI_CLI_NO_RELAUNCH':'true','GEMINI_API_KEY':'korix-local-placeholder-not-provider-key','GOOGLE_GEMINI_BASE_URL':base,'GEMINI_CLI_TRUST_WORKSPACE':'true','GEMINI_TELEMETRY_ENABLED':'false'}
  command=[node,str(root/'bundle/gemini.js')]
  version=subprocess.run(command+['--version'],env=env,cwd=home,capture_output=True,text=True,timeout=5,check=True).stdout.strip()
  if version!='0.66.0':raise ValueError('exact Gemini0.66.0 required')
  return subprocess.run(command+['-p',task,'-m','gemini-2.5-flash','--output-format','json','-e','none'],env=env,cwd=home,stdin=subprocess.DEVNULL,timeout=timeout).returncode

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['package','node','catalog']:p.add_argument('--'+key,required=True)
 p.add_argument('--timeout',type=float,default=300);p.add_argument('--controller-generation',action='store_true');a=p.parse_args();return run(a.package,a.node,a.catalog,a.timeout,a.controller_generation)
if __name__=='__main__':
 try:raise SystemExit(main())
 except (ValueError,KeyError,OSError,subprocess.SubprocessError):raise SystemExit('Pinned Gemini stopped: invalid/refused controller or client configuration.')
