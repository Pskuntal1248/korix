"""Fixed official Codex0.166.0 binary extraction for explicit image build.

No scripts or helper execution. Only the reviewed main binary is installed;
voice, code-mode and other helpers are intentionally unavailable in this port.
"""
import argparse,hashlib,json,os,tarfile,tempfile,urllib.request
from pathlib import Path
from .codex_client import BINARY_SHA256,BINARY_BYTES
URL='https://registry.npmjs.org/@openai/codex/-/codex-0.166.0-linux-x64.tgz'
SHA256='cbc00a26d3d0e2ceefc4be8891f8a81ef1e349b3b175bc0ae308762bc001fd93'
MAX_ARCHIVE=200_000_000
BINARY_MEMBER='package/vendor/x86_64-unknown-linux-musl/bin/codex'

def install_archive(archive,destination):
 archive,destination=Path(archive),Path(destination)
 if destination.exists() or destination.is_symlink():raise ValueError('new binary destination required')
 if archive.stat().st_size>MAX_ARCHIVE or hashlib.sha256(archive.read_bytes()).hexdigest()!=SHA256:raise ValueError('archive mismatch')
 expected=json.loads(Path(__file__).with_name('codex_members.json').read_text())
 with tarfile.open(archive,'r:gz') as tar:
  members=tar.getmembers()
  if len(members)!=len(expected) or any(not m.isfile() or m.name not in expected or m.size!=expected[m.name] for m in members) or len({m.name for m in members})!=len(expected):raise ValueError('exact vendor inventory required')
  member=tar.getmember(BINARY_MEMBER)
  if member.size!=BINARY_BYTES:raise ValueError('binary size mismatch')
  with tempfile.TemporaryDirectory(prefix='.codex-',dir=destination.parent) as temp:
   staged=Path(temp)/'binary';digest=hashlib.sha256()
   with tar.extractfile(member) as source,staged.open('xb') as output:
    for data in iter(lambda:source.read(1024*1024),b''):digest.update(data);output.write(data)
    output.flush();os.fsync(output.fileno())
   if digest.hexdigest()!=BINARY_SHA256:raise ValueError('binary hash mismatch')
   staged.chmod(0o555);os.link(staged,destination)

def download_install(destination):
 with tempfile.TemporaryDirectory(prefix='korix-codex-download-') as temp:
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
