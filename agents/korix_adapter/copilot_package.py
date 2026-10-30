"""Prepare an offline pinned Copilot image context. Never builds/runs it.

The unmodified vendor binary remains proprietary under its own included license.
Controller-generation mode deliberately overrides client sampling hints. This
is not a native-provider parity, Docker acceptance or model-quality claim.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import tempfile
from .copilot_client import BINARY_SHA256, BINARY_BYTES
from .control import load_bounded
from .native import catalog_names

LICENSE_SHA256='b9680937e10425bf19862908856c16ed274e6b81a1368bd62be7a757eab21628'

def prepare(binary,license_file,catalog_file,base,cap,destination,controller_generation=False,build_download=False):
    if not controller_generation:raise ValueError('explicit controller-generation mode required')
    if not re.fullmatch(r'[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base):
        raise ValueError('immutable Python3 glibc linux/amd64 base required')
    if type(cap) is not int or not 1<=cap<=65536:raise ValueError('exact reply cap required')
    binary,license_file=Path(binary) if binary else None,Path(license_file)
    destination=Path(destination).absolute()
    if destination.exists() or destination.is_symlink():raise ValueError('new context required')
    if not build_download and (binary is None or binary.is_symlink() or not binary.is_file() or binary.stat().st_size!=BINARY_BYTES):raise ValueError('exact binary required')
    if license_file.is_symlink() or not license_file.is_file() or license_file.stat().st_size>65536 or hashlib.sha256(license_file.read_bytes()).hexdigest()!=LICENSE_SHA256:raise ValueError('unaltered vendor license required')
    catalog=load_bounded(catalog_file);catalog_names(catalog)
    with tempfile.TemporaryDirectory(prefix='.copilot-context-',dir=destination.parent) as temp:
        root=Path(temp)/'context';root.mkdir()
        if not build_download:
            shutil.copyfile(binary,root/'copilot')
            digest=hashlib.sha256()
            with (root/'copilot').open('rb') as stream:
                for data in iter(lambda:stream.read(1024*1024),b''):digest.update(data)
            if digest.hexdigest()!=BINARY_SHA256:raise ValueError('binary hash mismatch')
            (root/'copilot').chmod(0o555)
        shutil.copyfile(license_file,root/'COPILOT-LICENSE.md')
        (root/'tools.json').write_text(json.dumps(catalog,separators=(',',':')))
        target=root/'korix_adapter';target.mkdir()
        for source in sorted(Path(__file__).resolve().parent.glob('*.py')):
            if source.is_symlink():raise ValueError('adapter symlink refused')
            shutil.copyfile(source,target/source.name)
        entry=['python3','-m','korix_adapter.supervisor','--timeout','300','--copilot-catalog','/opt/korix/tools.json','--opencode-max-tokens',str(cap),'--controller-generation','--','python3','-m','korix_adapter.copilot_client','--binary','/opt/korix/copilot','--catalog','/opt/korix/tools.json','--timeout','290','--controller-generation']
        (root/'launch.py').write_text('import os,sys\nfrom korix_adapter.client_profile import launch_args\na=launch_args('+repr(entry)+',os.environ,"copilot")\nos.execv(sys.executable,a)\n')
        (root/'Dockerfile').write_text('\n'.join(['# Offline prepared context; live containment NOT verified','FROM --platform=linux/amd64 '+base,'ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix','WORKDIR /opt/korix','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter',*(['RUN python3 -m korix_adapter.copilot_vendor --install /opt/korix/copilot'] if build_download else ['COPY --chmod=0555 copilot /opt/korix/copilot']),'COPY --chmod=0444 tools.json COPILOT-LICENSE.md launch.py /opt/korix/','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
        files={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob('*')) if p.is_file()}
        (root/'manifest.json').write_text(json.dumps({'client':'Copilot1.0.105 linux/amd64','base':base,'files':files,'reply_cap':cap,'controller_generation_override':True,'verified_container':False,'fixed_vendor_download_at_build':build_download},indent=2)+'\n')
        root.rename(destination)
    return destination

def main():
    p=argparse.ArgumentParser(description=__doc__)
    for name in ['license-file','catalog-file','base','destination']:p.add_argument('--'+name,required=True)
    group=p.add_mutually_exclusive_group(required=True);group.add_argument('--binary');group.add_argument('--build-download',action='store_true')
    p.add_argument('--cap',type=int,required=True);p.add_argument('--controller-generation',action='store_true')
    prepare(**vars(p.parse_args()));print('Offline Copilot context prepared; Docker build/run/isolation unverified.')
if __name__=='__main__':main()
