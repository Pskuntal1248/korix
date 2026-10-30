"""Prepare pinned harness support modules, not an agent/image or inference run."""
import argparse,hashlib,json,shutil,tempfile
from pathlib import Path
from .harness import EXPECTED,load

def prepare(source,destination):
    source=Path(source).absolute();load(source)
    destination=Path(destination).absolute()
    if destination.exists() or destination.is_symlink():raise ValueError('new destination required')
    with tempfile.TemporaryDirectory(prefix='.harness-',dir=destination.parent) as temp:
        root=Path(temp)/'support';root.mkdir()
        for rel,digest in EXPECTED.items():
            target=root/rel;target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source/rel,target)
            if hashlib.sha256(target.read_bytes()).hexdigest()!=digest:raise ValueError('copied source mismatch')
        load(root)
        (root/'manifest.json').write_text(json.dumps({'kind':'pinned harness support, not standalone agent','upstream':'ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d','files':EXPECTED,'billing_authority':'controller-only'},indent=2)+'\n')
        root.rename(destination)
    return destination

def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source',required=True);p.add_argument('--destination',required=True);a=p.parse_args();prepare(a.source,a.destination)
if __name__=='__main__':main()
