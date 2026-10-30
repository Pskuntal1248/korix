"""Verify/package licensed pinned SREGym wrapper source without executing it.

This is source reuse, not evidence of Docker/provider or hosted compatibility.
Never imports a bundled driver or runs an installer, CLI, HTTP or model call.
"""
import argparse,hashlib,json,shutil,tempfile
from pathlib import Path
PIN='ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d'
FAMILIES={'autosubmit','claudecode','claudecode_radar','cloudthinker','codex','copilot','cursor','demo','geminicli','harness','jev','mini_sre','opencode','stratus','tierzero'}

def verify(root):
 root=Path(root).absolute()
 if any(p.is_symlink() for p in [root,*root.parents]):raise ValueError('source root symlink refused')
 manifest=root/'manifest.json'
 if manifest.is_symlink() or not manifest.is_file() or manifest.stat().st_size>65536:raise ValueError('bounded pinned manifest required')
 from .chat_bridge import strict_json
 data=strict_json(manifest.read_text());files=data.get('files')
 if data.get('commit')!=PIN or not isinstance(files,dict) or not 1<=len(files)<=256 or 'LICENSE.txt' not in files:raise ValueError('pinned inventory required')
 # The committed inventory is independently anchored, not self-authorized by a
 # replacement manifest supplied by a caller.
 anchor=json.loads(Path(__file__).with_name('wrapper_hashes.json').read_text())
 if files!=anchor:raise ValueError('exact reviewed inventory required')
 actual=set()
 for path in root.rglob('*'):
  if path.is_symlink():raise ValueError('source symlink refused')
  if path.is_file():actual.add(str(path.relative_to(root)))
 if actual!=set(files)|{'manifest.json'}:raise ValueError('unexpected source files')
 for rel,digest in files.items():
  path=root/rel
  if path.stat().st_size>1<<20 or hashlib.sha256(path.read_bytes()).hexdigest()!=digest:raise ValueError('pinned file hash mismatch: '+rel)
 if {Path(rel).parts[1] for rel in files if rel.startswith('clients/') and len(Path(rel).parts)>2}!=FAMILIES:raise ValueError('all fifteen families required')
 return data

def prepare(source,destination):
 source=Path(source).absolute();data=verify(source);destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new destination required')
 with tempfile.TemporaryDirectory(prefix='.wrappers-',dir=destination.parent) as temporary:
  staged=Path(temporary)/'source';staged.mkdir()
  for rel in [*data['files'],'manifest.json']:
   target=staged/rel;target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source/rel,target)
  verify(staged);staged.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source',default=str(Path(__file__).resolve().parent.parent/'upstream_sregym'));p.add_argument('--destination');a=p.parse_args()
 if a.destination:prepare(a.source,a.destination)
 data=verify(a.source);print(json.dumps({'verified_source_files':len(data['files']),'families':sorted(FAMILIES),'commit':PIN,'can_execute':False,'warning':data['warning']},indent=2))
if __name__=='__main__':main()
