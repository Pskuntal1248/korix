"""Prepare offline native scripted/negative control context, never an agent score."""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .control import load_bounded,validate_script,negative_script
from .native import catalog_names

def prepare(catalog,base,destination,script=None,negative=False):
 if bool(script)==bool(negative):raise ValueError('choose fixed script or negative control')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('immutable Python3.12 base required')
 destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new context required')
 tools=load_bounded(catalog);catalog_names(tools)
 actions=negative_script(tools) if negative else validate_script(load_bounded(script),tools)
 with tempfile.TemporaryDirectory(prefix='.control-context-',dir=destination.parent) as tmp:
  root=Path(tmp)/'context';root.mkdir();target=root/'korix_adapter';target.mkdir()
  modules=Path(__file__).resolve().parent
  for file in modules.glob('*.py'):
   if file.is_symlink():raise ValueError('adapter symlink refused')
   shutil.copyfile(file,target/file.name)
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  (root/'actions.json').write_text(json.dumps(actions,separators=(',',':')))
  entry=['python3','-m','korix_adapter.supervisor','--timeout','300','--','python3','-m','korix_adapter.control','--catalog','/opt/korix/tools.json']+(['--autosubmit-negative'] if negative else ['--script','/opt/korix/actions.json'])
  (root/'launch.py').write_text('import os,sys\nos.execv(sys.executable,'+repr(entry)+')\n')
  (root/'Dockerfile').write_text('\n'.join(['# Native control, not autonomous agent quality','FROM '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0444 tools.json actions.json launch.py /opt/korix/','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'control':'negative' if negative else 'fixed script','autonomous_agent':False,'verified_container':False,'base':base,'files':files},indent=2)+'\n')
  root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['catalog','base','destination']:p.add_argument('--'+key,required=True)
 group=p.add_mutually_exclusive_group(required=True);group.add_argument('--script');group.add_argument('--negative',action='store_true')
 prepare(**vars(p.parse_args()));print('Offline control context prepared; image build/run unverified. Not autonomous quality.')
if __name__=='__main__':main()
