"""Fixed official vendor archive verification, for explicit image build only.

Never executes archive content or vendor install scripts. No credentials used.
"""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import tarfile
import tempfile
import urllib.request

URL = 'https://registry.npmjs.org/opencode-linux-x64-baseline/-/opencode-linux-x64-baseline-1.19.5.tgz'
ARCHIVE_SHA256 = '2249989386aab6b4055d0e8b79fa09874e715c3b15805728543211514b872d88'
BINARY_SHA256 = '7df4e4136301f16589b0f30bf91a61380fca5f8ef22dd36570f5ebe1d4ec802c'
BINARY_BYTES = 214386864
MAX_ARCHIVE = 100_000_000


def install_archive(archive, destination):
    destination = Path(destination)
    if destination.exists() or destination.is_symlink():
        raise ValueError('new binary destination required')
    archive = Path(archive)
    if archive.stat().st_size > MAX_ARCHIVE:
        raise ValueError('vendor archive too large')
    if hashlib.sha256(archive.read_bytes()).hexdigest() != ARCHIVE_SHA256:
        raise ValueError('vendor archive hash mismatch')
    with tarfile.open(archive, mode='r:gz') as tar:
        members = tar.getmembers()
        if len(members) != 2 or {m.name for m in members} != {'package/package.json', 'package/bin/opencode'} or any(not m.isfile() for m in members):
            raise ValueError('unexpected vendor archive members')
        member = tar.getmember('package/bin/opencode')
        if member.size != BINARY_BYTES:
            raise ValueError('vendor binary size mismatch')
        source = tar.extractfile(member)
        with tempfile.TemporaryDirectory(prefix='.opencode-', dir=destination.parent) as temp:
            staged = Path(temp) / 'binary'
            digest = hashlib.sha256()
            with source, staged.open('xb') as output:
                while True:
                    data = source.read(1024 * 1024)
                    if not data:
                        break
                    output.write(data)
                    digest.update(data)
                output.flush()
                os.fsync(output.fileno())
            if digest.hexdigest() != BINARY_SHA256:
                raise ValueError('vendor binary hash mismatch')
            staged.chmod(0o555)
            # Hard link refuses an existing destination, even in a race.
            os.link(staged, destination)


def download_install(destination):
    with tempfile.TemporaryDirectory(prefix='korix-vendor-') as temp:
        archive = Path(temp) / 'vendor.tgz'
        request = urllib.request.Request(URL, headers={'User-Agent': 'korix-pinned-build'})
        with urllib.request.urlopen(request, timeout=60) as response, archive.open('xb') as output:
            if response.url != URL:
                raise ValueError('vendor redirect refused')
            remaining = MAX_ARCHIVE
            while True:
                data = response.read(min(1024 * 1024, remaining + 1))
                if not data:
                    break
                remaining -= len(data)
                if remaining < 0:
                    raise ValueError('vendor archive too large')
                output.write(data)
        install_archive(archive, destination)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--install', required=True)
    download_install(parser.parse_args().install)
