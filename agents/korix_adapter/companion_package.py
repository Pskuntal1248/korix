"""Atomic offline companion source stack. No model, vendor or Docker effects.

Packages scoped Jev/Radar/weak-oracle/rollback endpoints, not their native vendor
wire protocols. Actual vendor launch/config merge remains separately verified.
"""
import argparse,hashlib,json,shutil,tempfile
from pathlib import Path
from .jev import load as load_jev,EXPECTED as JEV
from .stratus_oracle import result_type,SHA as ORACLE_SHA

def prepare(source,destination):
 source=Path(source).absolute();load_jev(source);result_type(source)
 expected=dict(JEV);expected['clients/stratus/weak_oracles/base_oracle.py']=ORACLE_SHA
 destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new companion stack context required')
 with tempfile.TemporaryDirectory(prefix='.companions-',dir=destination.parent) as temp:
  root=Path(temp)/'stack';root.mkdir();upstream=root/'upstream';upstream.mkdir()
  for rel,digest in expected.items():
   dest=upstream/rel;dest.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source/rel,dest)
   if hashlib.sha256(dest.read_bytes()).hexdigest()!=digest:raise ValueError('copied source changed')
  load_jev(upstream);result_type(upstream)
  target=root/'korix_adapter';target.mkdir()
  for file in Path(__file__).resolve().parent.glob('*.py'):
   if file.is_symlink():raise ValueError('adapter symlink refused')
   shutil.copyfile(file,target/file.name)
  (root/'README.txt').write_text('Offline scoped companion stack, not native vendor integration. Prepare private launch configs with korix_adapter.companion_config against fixed prepared paths/catalog/controller socket. No launch, account, model, container or paid effect occurs during packaging. Native vendor config merging and runtime acceptance remain separate. Weak observations do not establish independent repair success; rollback only covers journaled single-app visible environment.\n')
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'kind':'scoped offline companion stack','companions':['jev','radar-style','stratus-oracle','rollback'],'upstream_pin':'ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d','vendor_runtime_verified':False,'verified_container':False,'files':files},indent=2)+'\n')
  if sum(p.stat().st_size for p in root.rglob('*') if p.is_file())>8<<20:raise ValueError('bounded companion stack required')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source',required=True);p.add_argument('--destination',required=True);a=p.parse_args();prepare(a.source,a.destination)
if __name__=='__main__':main()
