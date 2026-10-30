"""Offline exact Gemini package/context preparation; no install/build or login.

Requires pre-reviewed Node20+ plus Python3 immutable base. Full license notice
and all449 original package files are retained. Optional native dependencies
are not bundled; no parity for PTY/keychain features is claimed.
"""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .gemini_client import verify
from .control import load_bounded
from .native import catalog_names

def prepare(package,catalog,base,destination,controller_generation=False,build_download=False):
 if not controller_generation:raise ValueError('explicit controller-generation required')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('reviewed immutable Python3/Node20+ linux/amd64 base required')
 source=verify(package) if not build_download else None;tools=load_bounded(catalog);catalog_names(tools)
 destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new context required')
 with tempfile.TemporaryDirectory(prefix='.gemini-context-',dir=destination.parent) as temp:
  root=Path(temp)/'context';root.mkdir()
  if not build_download:shutil.copytree(source,root/'gemini');verify(root/'gemini')
  modules=root/'korix_adapter';modules.mkdir()
  for p in sorted(Path(__file__).resolve().parent.glob('*')):
   if p.suffix in {'.py','.json'}:
    if p.is_symlink():raise ValueError('source symlink refused')
    shutil.copyfile(p,modules/p.name)
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  entry=['python3','-m','korix_adapter.supervisor','--timeout','300','--gemini-catalog','/opt/korix/tools.json','--opencode-max-tokens','1024','--controller-generation','--','python3','-m','korix_adapter.gemini_client','--package','/opt/korix/gemini','--node','/usr/bin/node','--catalog','/opt/korix/tools.json','--timeout','290','--controller-generation']
  # cap comes from controller environment, never fixed by untrusted task input.
  (root/'launch.py').write_text('import os,sys\nfrom korix_adapter.client_profile import launch_args\na=launch_args('+repr(entry)+',os.environ,"geminicli")\nos.execv(sys.executable,a)\n')
  (root/'Dockerfile').write_text('\n'.join(['# Requires reviewed immutable base containing /usr/bin/node20+ and python3','FROM --platform=linux/amd64 '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter',*(['RUN python3 -m korix_adapter.gemini_vendor --install /opt/korix/gemini'] if build_download else ['COPY --chmod=0444 gemini /opt/korix/gemini']),'COPY --chmod=0444 tools.json launch.py /opt/korix/','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'client':'Gemini0.66.0 package','base':base,'files':files,'controller_generation_override':True,'optional_native_dependencies':False,'verified_container':False,'fixed_vendor_download_at_build':build_download},indent=2)+'\n');root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 group=p.add_mutually_exclusive_group(required=True);group.add_argument('--package');group.add_argument('--build-download',action='store_true')
 for key in ['catalog','base','destination']:p.add_argument('--'+key,required=True)
 p.add_argument('--controller-generation',action='store_true');prepare(**vars(p.parse_args()))
if __name__=='__main__':main()
