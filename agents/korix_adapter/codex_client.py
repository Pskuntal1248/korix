"""Pinned Codex0.166.0 offline Responses launcher, scoped MCP only."""
import argparse,hashlib,json,os,subprocess,sys,tempfile
from pathlib import Path
from urllib.parse import urlsplit
from .control import load_bounded
from .native import catalog_names
BINARY_BYTES=319346888
BINARY_SHA256='b8a11fedf24b2dfb59a70c9e52b030f9a508dcd49cd2dd0d41956f4c785156b8'

def run(binary,catalog_file,timeout=300,controller_generation=False):
 if not controller_generation or os.environ.get('KORIX_NATIVE_ENVELOPE')!='full-client':raise ValueError('explicit full-client/controller-generation required')
 binary=Path(binary)
 if not binary.is_absolute() or binary.is_symlink() or not binary.is_file() or binary.stat().st_size!=BINARY_BYTES or not 0<timeout<=3600:raise ValueError('pinned binary and deadline required')
 digest=hashlib.sha256()
 with binary.open('rb') as stream:
  for data in iter(lambda:stream.read(1024*1024),b''):digest.update(data)
 if digest.hexdigest()!=BINARY_SHA256:raise ValueError('exact reviewed Codex required')
 task=os.environ.get('KORIX_TASK','')
 if not task or len(task.encode())>8192:raise ValueError('complete task required')
 base=os.environ['KORIX_CHAT_BASE_URL'];url=urlsplit(base)
 if url.scheme!='http' or url.hostname!='127.0.0.1' or not url.port or url.username or url.password or url.path!='/v1' or url.query or url.fragment:raise ValueError('fixed local Responses route required')
 tools=load_bounded(catalog_file);catalog_names(tools);root=str(Path(__file__).resolve().parents[1])
 with tempfile.TemporaryDirectory(prefix='korix-codex-') as home:
  env={'HOME':home,'CODEX_HOME':home,'TMPDIR':home,'PATH':'/usr/bin:/bin','NO_COLOR':'1'}
  config='features.goals=false\nfeatures.view_image=false\nfeatures.default_mode_request_user_input=false\n[mcp_servers.korix]\ncommand='+json.dumps(sys.executable)+'\nargs='+json.dumps(['-m','korix_adapter','--socket',os.environ['KORIX_CONTROLLER_SOCKET'],'--catalog',str(Path(catalog_file).resolve())])+'\nrequired=true\ndefault_tools_approval_mode="approve"\n[mcp_servers.korix.env]\nPYTHONPATH='+json.dumps(root)+'\n'
  (Path(home)/'config.toml').write_text(config)
  if subprocess.run([str(binary),'--version'],env=env,cwd=home,capture_output=True,text=True,timeout=5,check=True).stdout.strip()!='codex-cli 0.166.0':raise ValueError('exact version required')
  args=[str(binary),'exec','--skip-git-repo-check','--ephemeral','--sandbox','read-only','--json','-m','korix-controller','-c','model_provider="korix"','-c','model_providers.korix.name="Korix private controller"','-c','model_providers.korix.base_url='+json.dumps(base),'-c','model_providers.korix.wire_api="responses"','-c','model_providers.korix.requires_openai_auth=false','-c','web_search="disabled"','-c','features.multi_agent=false','-c','features.shell_tool=false','--disable','apps','--disable','plugins',task]
  return subprocess.run(args,env=env,cwd=home,stdin=subprocess.DEVNULL,timeout=timeout).returncode

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--binary',required=True);p.add_argument('--catalog',required=True);p.add_argument('--timeout',type=float,default=300);p.add_argument('--controller-generation',action='store_true');a=p.parse_args();return run(a.binary,a.catalog,a.timeout,a.controller_generation)
if __name__=='__main__':
 try:raise SystemExit(main())
 except (ValueError,KeyError,OSError,subprocess.SubprocessError):raise SystemExit('Pinned Codex stopped: invalid/refused controller or client configuration.')
