"""Prepare an offline interactive native demo context; no Docker execution."""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .control import load_bounded,validate_script
from .native import catalog_names

def prepare(catalog,script,base,destination,max_seconds=60):
 if type(max_seconds) is not int or not 1<=max_seconds<=290:raise ValueError('bounded demo duration required')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('immutable Python3.12 base required')
 tools=load_bounded(catalog);catalog_names(tools);actions=validate_script(load_bounded(script),tools)
 destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new context required')
 with tempfile.TemporaryDirectory(prefix='.demo-context-',dir=destination.parent) as tmp:
  root=Path(tmp)/'context';root.mkdir();target=root/'korix_adapter';target.mkdir()
  for file in Path(__file__).resolve().parent.glob('*.py'):
   if file.is_symlink():raise ValueError('module symlink refused')
   shutil.copyfile(file,target/file.name)
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  (root/'actions.json').write_text(json.dumps(actions,separators=(',',':')))
  # Fresh private triggers exist only on the bounded container-local tmpfs.
  launch="import os,sys\nos.mkdir('/work/private-demo',0o700)\nos.execv(sys.executable,"+repr(['python3','-m','korix_adapter.supervisor','--timeout','300','--','python3','-m','korix_adapter.demo','--catalog','/opt/korix/tools.json','--script','/opt/korix/actions.json','--triggers','/work/private-demo','--max-seconds',str(max_seconds)])+")\n"
  (root/'launch.py').write_text(launch)
  (root/'Dockerfile').write_text('\n'.join(['# Native interactive control, not upstream driver compatibility','FROM '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0444 tools.json actions.json launch.py /opt/korix/','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'control':'interactive-native-demo','autonomous_agent':False,'verified_container':False,'upstream_driver_compatibility':False,'base':base,'max_seconds':max_seconds,'files':files},indent=2)+'\n')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['catalog','script','base','destination']:p.add_argument('--'+key,required=True)
 p.add_argument('--max-seconds',type=int,default=60)
 prepare(**vars(p.parse_args()));print('Offline interactive control context prepared; Docker/containment unverified.')
if __name__=='__main__':main()
