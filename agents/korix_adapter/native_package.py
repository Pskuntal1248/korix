"""Prepare a dependency-free native reference-agent context; no Docker calls."""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .control import load_bounded
from .native import catalog_names

def prepare(catalog,base,destination,max_steps=64,max_seconds=290):
 tools=load_bounded(catalog);catalog_names(tools)
 if type(max_steps) is not int or not 1<=max_steps<=100 or type(max_seconds) is not int or not 1<=max_seconds<=290:raise ValueError('bounded reference loop required')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('immutable Python3.12 base required')
 destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new context required')
 with tempfile.TemporaryDirectory(prefix='.native-context-',dir=destination.parent) as tmp:
  root=Path(tmp)/'context';root.mkdir();target=root/'korix_adapter';target.mkdir()
  for source in Path(__file__).resolve().parent.glob('*.py'):
   if source.is_symlink():raise ValueError('adapter symlink refused')
   shutil.copyfile(source,target/source.name)
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  entry=['python3','-m','korix_adapter.supervisor','--timeout','300','--','python3','-m','korix_adapter.native','--catalog','/opt/korix/tools.json','--max-steps',str(max_steps),'--max-seconds',str(max_seconds)]
  (root/'launch.py').write_text('import os,sys\nos.execv(sys.executable,'+repr(entry)+')\n')
  (root/'Dockerfile').write_text('\n'.join(['# Native reference agent; no SREGym family identity claimed','FROM '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0444 tools.json launch.py /opt/korix/','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'agent':'korix-native-reference','verified_container':False,'verified_autonomous_quality':False,'base':base,'max_steps':max_steps,'max_seconds':max_seconds,'files':files},indent=2)+'\n')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['catalog','base','destination']:p.add_argument('--'+key,required=True)
 p.add_argument('--max-steps',type=int,default=64);p.add_argument('--max-seconds',type=int,default=290)
 prepare(**vars(p.parse_args()));print('Native reference context prepared; Docker and autonomous quality unverified.')
if __name__=='__main__':main()
