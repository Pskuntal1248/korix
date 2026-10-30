"""Prepare an exact mini_sre scoped-port offline context; no Docker execution."""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .mini_source import verify,expected
from .control import load_bounded
from .native import catalog_names

def prepare(source,wheels,catalog,base,destination):
 source=verify(source);wheels=Path(wheels);destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new context required')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('immutable Python3.12 base required')
 tools=load_bounded(catalog);names=catalog_names(tools)
 if not set(names)<= {'get_env','set_env','submit_diagnosis','logs','app_status','app_metrics','restart_app','submit'} or 'submit' not in names:raise ValueError('scoped mini-sre catalog required')
 modules=Path(__file__).resolve().parent
 lock=json.loads((modules/'mini_dependencies.json').read_text())
 for item in lock:
  wheel=wheels/item['filename']
  if wheel.is_symlink() or not wheel.is_file() or wheel.stat().st_size>4<<20 or hashlib.sha256(wheel.read_bytes()).hexdigest()!=item['sha256']:raise ValueError('exact dependency wheel required')
 with tempfile.TemporaryDirectory(prefix='.mini-context-',dir=destination.parent) as tmp:
  root=Path(tmp)/'context';root.mkdir();upstream=root/'upstream';upstream.mkdir()
  for name in expected:
   dest=upstream/name;dest.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source/name,dest)
  verify(upstream)
  target=root/'korix_adapter';target.mkdir()
  for file in modules.glob('*.py'):
   if file.is_symlink():raise ValueError('module symlink refused')
   shutil.copyfile(file,target/file.name)
  shutil.copyfile(modules/'mini_dependencies.json',target/'mini_dependencies.json')
  wheels_out=root/'wheels';wheels_out.mkdir()
  requirements=[]
  for item in lock:
   shutil.copyfile(wheels/item['filename'],wheels_out/item['filename'])
   if hashlib.sha256((wheels_out/item['filename']).read_bytes()).hexdigest()!=item['sha256']:raise ValueError('dependency changed during snapshot')
   requirements.append(item['name']+'=='+item['version']+' --hash=sha256:'+item['sha256'])
  (root/'requirements.txt').write_text('\n'.join(requirements)+'\n')
  probe=modules.parent/'client-probes/mini_sre_scoped_probe.py'
  if probe.is_symlink():raise ValueError('entry symlink refused')
  shutil.copyfile(probe,root/'mini_entry.py')
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  entry=['python3','-m','korix_adapter.supervisor','--timeout','300','--','python3','/opt/korix/mini_entry.py']
  (root/'launch.py').write_text('import os,sys\nfrom korix_adapter.mini_profile import controls\nlimits=controls(os.environ)\nentry='+repr(entry)+'\nif limits["profile"]=="sregym-mini-sre":entry[4]=str(limits["seconds"])\nos.execv(sys.executable,entry)\n')
  (root/'Dockerfile').write_text('\n'.join(['# Offline pinned source/dependencies; build/run acceptance unverified','FROM '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix KORIX_MINI_SRE_SOURCE=/opt/korix/upstream','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0555 wheels /opt/korix/wheels','COPY --chmod=0444 requirements.txt tools.json launch.py mini_entry.py /opt/korix/','COPY --chmod=0555 upstream /opt/korix/upstream','RUN python3 -m pip install --no-index --no-deps --require-hashes --find-links=/opt/korix/wheels -r /opt/korix/requirements.txt && rm -r /opt/korix/wheels','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'client':'pinned mini_sre scoped-command semantic port','verified_container':False,'base':base,'files':files},indent=2)+'\n')
  if sum(p.stat().st_size for p in root.rglob('*') if p.is_file())>8<<20:raise ValueError('context exceeds finite snapshot bound')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['source','wheels','catalog','base','destination']:p.add_argument('--'+key,required=True)
 prepare(**vars(p.parse_args()))
 print('Offline context prepared; image build/run/containment NOT verified.')
if __name__=='__main__':main()
