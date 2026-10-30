"""Prepare an offline exact-source Stratus base-graph port, not its full driver."""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .stratus import verify,EXPECTED
from .chat_bridge import strict_json
from .control import load_bounded
from .native import catalog_names

def prepare(source,wheels,catalog,base,destination,max_steps=20,max_seconds=290):
 source=verify(source);wheels=Path(wheels);destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new context required')
 if type(max_steps) is not int or not 1<=max_steps<=64 or type(max_seconds) is not int or not 1<=max_seconds<=1800:raise ValueError('bounded graph required')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('immutable Python3.12 linux/amd64 base required')
 tools=load_bounded(catalog);catalog_names(tools)
 modules=Path(__file__).resolve().parent
 lock=strict_json((modules/'stratus_wheels.json').read_text());versions=strict_json((modules/'stratus_dependencies.json').read_text())
 if not isinstance(lock,list) or len(lock)!=len(versions):raise ValueError('complete fixed wheel inventory required')
 normalize=lambda s:re.sub(r'[-_.]+','-',s).lower()
 if {normalize(i['name']):i['version'] for i in lock}!={normalize(n):v for n,v in versions.items()}:raise ValueError('dependency inventories differ')
 for item in lock:
  name=item['filename']
  if Path(name).name!=name or not name.endswith('.whl'):raise ValueError('wheel filename refused')
  wheel=wheels/name
  if any(p.is_symlink() for p in [wheel,*wheel.parents]) or not wheel.is_file() or wheel.stat().st_size>16<<20 or hashlib.sha256(wheel.read_bytes()).hexdigest()!=item['sha256']:raise ValueError('exact dependency wheel required')
 with tempfile.TemporaryDirectory(prefix='.stratus-context-',dir=destination.parent) as tmp:
  root=Path(tmp)/'context';root.mkdir();upstream=root/'upstream';upstream.mkdir()
  for name in EXPECTED:
   dest=upstream/name;dest.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source/name,dest)
  verify(upstream)
  target=root/'korix_adapter';target.mkdir()
  for file in modules.glob('*.py'):
   if file.is_symlink():raise ValueError('module symlink refused')
   shutil.copyfile(file,target/file.name)
  for name in ['stratus_dependencies.json','stratus_wheels.json']:shutil.copyfile(modules/name,target/name)
  wheelout=root/'wheels';wheelout.mkdir();requirements=[]
  for item in lock:
   dest=wheelout/item['filename'];shutil.copyfile(wheels/item['filename'],dest)
   if hashlib.sha256(dest.read_bytes()).hexdigest()!=item['sha256']:raise ValueError('wheel changed during snapshot')
   requirements.append(item['name']+'=='+item['version']+' --hash=sha256:'+item['sha256'])
  (root/'requirements.txt').write_text('\n'.join(requirements)+'\n')
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  entry=['python3','-m','korix_adapter.supervisor','--timeout',str(max_seconds),'--','python3','-m','korix_adapter.stratus','--source','/opt/korix/upstream','--catalog','/opt/korix/tools.json','--max-steps',str(max_steps)]
  (root/'launch.py').write_text('import os,sys\nfrom korix_adapter.stratus_profile import controls\nlimits=controls(os.environ,'+str(max_steps)+','+str(max_seconds)+')\nentry='+repr(entry)+'\nentry[4]=str(limits["seconds"])\nentry[-1]=str(limits["steps"])\nos.execv(sys.executable,entry)\n')
  (root/'Dockerfile').write_text('\n'.join(['# Exact-source base graph only; full Stratus and Docker acceptance unverified','FROM --platform=linux/amd64 '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0555 upstream /opt/korix/upstream','COPY --chmod=0555 wheels /opt/korix/wheels','COPY --chmod=0444 requirements.txt tools.json launch.py /opt/korix/','RUN --network=none python3 -m pip install --no-index --no-deps --require-hashes --find-links=/opt/korix/wheels -r /opt/korix/requirements.txt && python3 -m pip check && python3 -c "from korix_adapter.stratus import verify_dependencies; verify_dependencies()" && rm -r /opt/korix/wheels','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'client':'pinned-Stratus-BaseAgent-scoped-port','verified_container':False,'full_driver_compatibility':False,'transitive_source_audit':False,'platform':'linux/amd64','base':base,'max_steps':max_steps,'max_seconds':max_seconds,'files':files},indent=2)+'\n')
  if sum(p.stat().st_size for p in root.rglob('*') if p.is_file())>64<<20:raise ValueError('bounded graph context required')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['source','wheels','catalog','base','destination']:p.add_argument('--'+key,required=True)
 p.add_argument('--max-steps',type=int,default=20);p.add_argument('--max-seconds',type=int,default=290)
 prepare(**vars(p.parse_args()));print('Offline base-graph context prepared; full Stratus, Docker and model quality unverified.')
if __name__=='__main__':main()
