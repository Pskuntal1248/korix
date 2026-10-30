#!/usr/bin/env python3
"""Preserving update from frozen delivered baseline. Dry-run unless --apply.

Existing files must match baseline or new bytes. Any conflict stops the entire
operation before writing. No git reset, checkout, deletion or automatic merge.
"""
import argparse,hashlib,json,os,pathlib,tempfile
p=argparse.ArgumentParser(description=__doc__);p.add_argument('--repo',required=True);p.add_argument('--apply',action='store_true');a=p.parse_args()
source=pathlib.Path(__file__).resolve().parent.parent;target=pathlib.Path(a.repo).absolute();manifest=json.loads((source/'handoff/changes.json').read_text())
if not target.is_dir() or target.is_symlink():raise SystemExit('STOP: existing non-symlink repository required')
plan=[];conflicts=[]
def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
for item in manifest:
 rel=pathlib.PurePosixPath(item['path'])
 if rel.is_absolute() or '..' in rel.parts:raise SystemExit('STOP: unsafe manifest')
 src=source/rel;dst=target/rel
 if any(p.is_symlink() for p in [dst,*dst.parents]) or not src.is_file() or sha(src)!=item['sha256']:raise SystemExit('STOP: unsafe path or source changed: '+str(rel))
 if dst.exists():
  if not dst.is_file():conflicts.append(str(rel));continue
  actual=sha(dst)
  if actual==item['sha256']:continue
  if item['baseline_sha256'] is None or actual!=item['baseline_sha256']:conflicts.append(str(rel));continue
 elif item['baseline_sha256'] is not None:conflicts.append(str(rel));continue
 plan.append((src,dst,item))
if conflicts:
 print('STOP: local edits or missing baseline files. Nothing changed. Keep your edits and merge these paths manually:')
 print('\n'.join(conflicts));raise SystemExit(2)
print(str(len(plan))+' files can be updated; unrelated files remain untouched.')
if not a.apply:print('Dry-run only. Re-run with --apply after reviewing.');raise SystemExit(0)
# Recheck entire plan immediately before first write. User must not edit during apply.
for src,dst,item in plan:
 if dst.exists() and sha(dst)!=item['baseline_sha256']:raise SystemExit('STOP: file changed during review')
 if not dst.exists() and item['baseline_sha256'] is not None:raise SystemExit('STOP: baseline disappeared')
backup=pathlib.Path(tempfile.mkdtemp(prefix='korix-pre-update-',dir=target.parent));os.chmod(backup,0o700)
for src,dst,item in plan:
 if dst.exists():
  b=backup/item['path'];b.parent.mkdir(parents=True,exist_ok=True);b.write_bytes(dst.read_bytes());b.chmod(dst.stat().st_mode&0o777)
 dst.parent.mkdir(parents=True,exist_ok=True)
 fd,tmp=tempfile.mkstemp(prefix='.korix-update-',dir=dst.parent)
 try:
  with os.fdopen(fd,'wb') as stream:stream.write(src.read_bytes());stream.flush();os.fsync(stream.fileno())
  os.chmod(tmp,src.stat().st_mode&0o777);os.replace(tmp,dst)
 finally:
  if os.path.exists(tmp):os.unlink(tmp)
print('Applied '+str(len(plan))+' files. Backup: '+str(backup))
print('No credentials, Docker resources or provider requests were used. Run local checks before your own runtime test.')
