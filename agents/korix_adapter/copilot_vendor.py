"""Fixed unmodified official Copilot archive, explicit build-time download only.

No scripts, account access or client execution. License is retained alongside
binary. This helper itself grants no service-use or redistribution permission.
"""
import argparse
import hashlib
import os
from pathlib import Path
import tarfile
import tempfile
import urllib.request
from .copilot_client import BINARY_SHA256,BINARY_BYTES
from .copilot_package import LICENSE_SHA256
URL='https://registry.npmjs.org/@github/copilot-linux-x64/-/copilot-linux-x64-1.0.105.tgz'
ARCHIVE_SHA256='aa65846d4c0c6b83e8eb0726fef3de5f38a13b3f17bffeb7674882e79f4ec2d3'
MAX_ARCHIVE=150_000_000

def install_archive(archive,destination):
    archive,destination=Path(archive),Path(destination)
    if destination.exists() or destination.is_symlink():raise ValueError('new binary destination required')
    if archive.stat().st_size>MAX_ARCHIVE or hashlib.sha256(archive.read_bytes()).hexdigest()!=ARCHIVE_SHA256:raise ValueError('archive mismatch')
    with tarfile.open(archive,'r:gz') as tar:
        members=tar.getmembers()
        if len(members)!=4 or {m.name for m in members}!={'package/copilot','package/package.json','package/LICENSE.md','package/README.md'} or any(not m.isfile() for m in members):raise ValueError('unexpected vendor members')
        license=tar.getmember('package/LICENSE.md')
        if license.size>65536 or hashlib.sha256(tar.extractfile(license).read()).hexdigest()!=LICENSE_SHA256:raise ValueError('license mismatch')
        member=tar.getmember('package/copilot')
        if member.size!=BINARY_BYTES:raise ValueError('binary size mismatch')
        with tempfile.TemporaryDirectory(prefix='.copilot-',dir=destination.parent) as temp:
            staged=Path(temp)/'binary';digest=hashlib.sha256()
            with tar.extractfile(member) as source,staged.open('xb') as output:
                for data in iter(lambda:source.read(1024*1024),b''):output.write(data);digest.update(data)
                output.flush();os.fsync(output.fileno())
            if digest.hexdigest()!=BINARY_SHA256:raise ValueError('binary hash mismatch')
            staged.chmod(0o555);os.link(staged,destination)

def download_install(destination):
    with tempfile.TemporaryDirectory(prefix='korix-copilot-vendor-') as temp:
        archive=Path(temp)/'vendor.tgz'
        with urllib.request.urlopen(URL,timeout=60) as response,archive.open('xb') as output:
            if response.url!=URL:raise ValueError('redirect refused')
            remaining=MAX_ARCHIVE
            while True:
                data=response.read(min(1024*1024,remaining+1))
                if not data:break
                remaining-=len(data)
                if remaining<0:raise ValueError('archive exceeds bound')
                output.write(data)
        install_archive(archive,destination)

def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--install',required=True);a=p.parse_args();download_install(a.install)
if __name__=='__main__':main()
