"""Atomic offline Jev MCP companion source package, not a primary agent/image."""
import argparse,hashlib,json,shutil,tempfile
from pathlib import Path
from .jev import EXPECTED,load

def prepare(source,destination):
 source=Path(source).absolute();load(source);destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new destination required')
 with tempfile.TemporaryDirectory(prefix='.jev-',dir=destination.parent) as temp:
  root=Path(temp)/'companion';root.mkdir();upstream=root/'upstream';upstream.mkdir()
  for rel,digest in EXPECTED.items():
   target=upstream/rel;target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source/rel,target)
   if hashlib.sha256(target.read_bytes()).hexdigest()!=digest:raise ValueError('copied pinned source mismatch')
  load(upstream)
  modules=Path(__file__).resolve().parent;target=root/'korix_adapter';target.mkdir()
  for name in ['__init__.py','jev.py','jev_controller.py','jev_mcp.py','control.py','channel.py','mcp.py','native.py','chat_bridge.py']:
   if (modules/name).is_symlink():raise ValueError('adapter symlink refused')
   shutil.copyfile(modules/name,target/name)
  (root/'README.txt').write_text('Jev scoped MCP companion, not primary repair agent or TypeSafe compatibility.\nRun only within the authorized private controller supervisor.\npython3 -m korix_adapter.jev_mcp --source upstream --socket CONTROLLER_SOCKET --scope OPAQUE_RUN_ID --catalog FIXED_CONTROLLER_CATALOG\nAll evaluator calls share controller billing/allowance. Unknown billing/refusals stop.\nNo shell/network provider/hidden grader is exposed. App-status snapshot differs from Kubernetes.\nTool arguments cannot choose socket/catalog/scope or read files.\n')
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in root.rglob('*') if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'kind':'Jev scoped MCP companion, not primary agent','upstream_pin':'ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d','provider':'common controller, NOT TypeSafe','verified_container':False,'files':files},indent=2)+'\n')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source',required=True);p.add_argument('--destination',required=True);a=p.parse_args();prepare(a.source,a.destination)
if __name__=='__main__':main()
