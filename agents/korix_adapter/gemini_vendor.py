"""Hash-pinned official Gemini archive install for an explicit image build.

No scripts or client execution. Original source/license inventory is preserved.
"""
import argparse,hashlib,os,tarfile,tempfile,urllib.request
from pathlib import Path
from .gemini_client import verify
URL='https://registry.npmjs.org/@google/gemini-cli/-/gemini-cli-0.66.0.tgz'
SHA256='269734d35287fbd8ed2982534258ecf4a95f184b6e06e6732e0d6850c28701d9'
MAX_ARCHIVE=30_000_000

def install_archive(archive,destination):
 archive,destination=Path(archive),Path(destination)
 if destination.exists() or destination.is_symlink():raise ValueError('new destination required')
 if archive.stat().st_size>MAX_ARCHIVE or hashlib.sha256(archive.read_bytes()).hexdigest()!=SHA256:raise ValueError('archive mismatch')
 import json
 expected=json.loads(Path(__file__).with_name('gemini_files.json').read_text())
 with tempfile.TemporaryDirectory(prefix='.gemini-vendor-',dir=destination.parent) as temp:
  root=Path(temp)/'package';root.mkdir()
  with tarfile.open(archive,'r:gz') as tar:
   members=tar.getmembers()
   if len(members)!=len(expected) or any(not m.isfile() or not m.name.startswith('package/') or m.name[len('package/'):] not in expected for m in members) or len({m.name for m in members})!=len(expected):raise ValueError('exact source members required')
   for member in members:
    rel=member.name[len('package/'):]
    if member.size>100_000_000:raise ValueError('member size exceeded')
    target=root/rel;target.parent.mkdir(parents=True,exist_ok=True);digest=hashlib.sha256()
    with tar.extractfile(member) as source,target.open('xb') as output:
     for data in iter(lambda:source.read(1024*1024),b''):digest.update(data);output.write(data)
    if digest.hexdigest()!=expected[rel]:raise ValueError('package member hash mismatch')
  verify(root);root.rename(destination)

def download_install(destination):
 with tempfile.TemporaryDirectory(prefix='korix-gemini-download-') as temp:
  archive=Path(temp)/'vendor.tgz'
  with urllib.request.urlopen(URL,timeout=60) as response,archive.open('xb') as output:
   if response.url!=URL:raise ValueError('redirect refused')
   left=MAX_ARCHIVE
   while True:
    data=response.read(min(1024*1024,left+1))
    if not data:break
    left-=len(data)
    if left<0:raise ValueError('archive too large')
    output.write(data)
  install_archive(archive,destination)
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--install',required=True);a=p.parse_args();download_install(a.install)
if __name__=='__main__':main()
