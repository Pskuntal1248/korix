"""Small offline Codex build context; exact later build download is explicit.

No binary/install/network/client operation in preparation. License/notice kept.
"""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .control import load_bounded
from .native import catalog_names
LICENSE='d17f227e4df5da1600391338865ce0f3055211760a36688f816941d58232d8dc'
NOTICE='9d71575ecfd9a843fc1677b0efb08053c6ba9fd686a0de1a6f5382fd3c220915'

def prepare(catalog,license_file,notice_file,base,destination,controller_generation=False):
 if not controller_generation:raise ValueError('explicit controller-generation required')
 if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):raise ValueError('immutable Python3 linux/amd64 base required')
 tools=load_bounded(catalog);catalog_names(tools)
 for file,digest in [(license_file,LICENSE),(notice_file,NOTICE)]:
  file=Path(file)
  if file.is_symlink() or not file.is_file() or file.stat().st_size>65536 or hashlib.sha256(file.read_bytes()).hexdigest()!=digest:raise ValueError('exact vendor license/notice required')
 destination=Path(destination).absolute()
 if destination.exists() or destination.is_symlink():raise ValueError('new destination required')
 with tempfile.TemporaryDirectory(prefix='.codex-context-',dir=destination.parent) as temp:
  root=Path(temp)/'context';root.mkdir();modules=root/'korix_adapter';modules.mkdir()
  for p in sorted(Path(__file__).resolve().parent.glob('*')):
   if p.suffix in {'.py','.json'}:
    if p.is_symlink():raise ValueError('source symlink refused')
    shutil.copyfile(p,modules/p.name)
  shutil.copyfile(license_file,root/'CODEX-LICENSE');shutil.copyfile(notice_file,root/'CODEX-NOTICE')
  probes=root/'client-probes';probes.mkdir();shutil.copyfile(Path(__file__).resolve().parents[1]/'client-probes/codex-0.166.0-protocol.json',probes/'codex-0.166.0-protocol.json')
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  entry=['python3','-m','korix_adapter.supervisor','--timeout','300','--codex-catalog','/opt/korix/tools.json','--opencode-max-tokens','1024','--controller-generation','--','python3','-m','korix_adapter.codex_client','--binary','/opt/korix/codex','--catalog','/opt/korix/tools.json','--timeout','290','--controller-generation']
  (root/'launch.py').write_text('import os,sys\nfrom korix_adapter.client_profile import launch_args\na=launch_args('+repr(entry)+',os.environ,"codex")\nos.execv(sys.executable,a)\n')
  (root/'Dockerfile').write_text('\n'.join(['# Explicit later build downloads fixed reviewed vendor binary','FROM --platform=linux/amd64 '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0444 client-probes /opt/korix/client-probes','COPY --chmod=0444 tools.json CODEX-LICENSE CODEX-NOTICE launch.py /opt/korix/','RUN python3 -m korix_adapter.codex_vendor --install /opt/korix/codex','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
  (root/'manifest.json').write_text(json.dumps({'client':'Codex0.166.0','files':files,'base':base,'verified_container':False,'fixed_vendor_download_at_build':True,'controller_generation_override':True,'optional_vendor_helpers':False},indent=2)+'\n');root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for key in ['catalog','license-file','notice-file','base','destination']:p.add_argument('--'+key,required=True)
 p.add_argument('--controller-generation',action='store_true');prepare(**vars(p.parse_args()))
if __name__=='__main__':main()
