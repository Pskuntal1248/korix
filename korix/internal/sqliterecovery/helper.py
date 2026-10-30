"""Fixed SQLite backup/table-loss/restore helper for run-owned volumes only."""
import hashlib
import json
import os
import re
import sqlite3
import stat
import sys
import urllib.parse

source, archive, operation, table, expected_hash = sys.argv[1:6]
LIMIT = 16 * 1024 * 1024

def safe_file(path, exists=True):
    # Caller mounts only admitted volume roots. No nested files/sidecars/links.
    parent=os.path.dirname(path)
    if os.path.islink(parent) or not os.path.isdir(parent):
        raise ValueError("directory")
    for suffix in ("-wal", "-shm", "-journal"):
        if os.path.lexists(path+suffix):
            raise ValueError("sidecars")
    if exists:
        s=os.lstat(path)
        if not stat.S_ISREG(s.st_mode) or s.st_nlink!=1 or s.st_size>LIMIT:
            raise ValueError("file")
    elif os.path.lexists(path):
        raise ValueError("already exists")

def digest(path):
    safe_file(path)
    with open(path,"rb") as f:
        h=hashlib.sha256()
        for block in iter(lambda:f.read(65536),b""):h.update(block)
        return h.hexdigest()

def connect(path,readonly=False):
    c=sqlite3.connect("file:"+urllib.parse.quote(path,safe="/")+"?mode="+("ro" if readonly else "rw"),uri=True,timeout=2)
    if readonly:c.execute("PRAGMA query_only=ON")
    if c.execute("PRAGMA integrity_check").fetchall()!=[("ok",)]:
        c.close();raise ValueError("integrity")
    return c

try:
    if operation not in ("snapshot","drop","missing","restore","verify"):
        raise ValueError("operation")
    if not re.fullmatch(r"[a-z][a-z0-9_]{0,62}",table) or table.startswith("sqlite_"):
        raise ValueError("table")
    safe_file(source)
    if operation=="snapshot":
        safe_file(archive,False)
        # Exclusive file protects against replacement/repeated snapshot.
        fd=os.open(archive,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600);os.close(fd)
        src=connect(source,True)
        dst=sqlite3.connect(archive,timeout=2)
        dst.execute("PRAGMA max_page_count=4096")
        src.backup(dst,pages=64)
        dst.close();src.close()
        safe_file(archive)
        check=connect(archive,True);check.close()
        with open(archive,"rb") as f:os.fsync(f.fileno())
        directory=os.open(os.path.dirname(archive),os.O_RDONLY);os.fsync(directory);os.close(directory)
        print(json.dumps({"confirmed":True,"sha256":digest(archive)}))
    else:
        if not re.fullmatch(r"[a-f0-9]{64}",expected_hash) or digest(archive)!=expected_hash:
            raise ValueError("archive identity")
        if operation=="verify":
            check=connect(archive,True);check.close()
        elif operation=="restore":
            src=connect(archive,True);dst=connect(source)
            src.backup(dst,pages=64);dst.close();src.close()
            check=connect(source,True);check.close()
            with open(source,"rb") as f:os.fsync(f.fileno())
        else:
            c=connect(source,operation=="missing")
            if operation=="drop":
                c.execute("BEGIN IMMEDIATE")
                if c.execute("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?",(table,)).fetchone()[0]!=1:
                    raise ValueError("table absent")
                c.execute('DROP TABLE "'+table+'"');c.commit()
            missing=c.execute("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?",(table,)).fetchone()[0]==0
            c.close()
            if not missing:raise ValueError("table still present")
        print(json.dumps({"confirmed":True,"sha256":expected_hash}))
except (OSError,sqlite3.Error,ValueError,TypeError,KeyError):
    print(json.dumps({"confirmed":False}))
    sys.exit(2)
