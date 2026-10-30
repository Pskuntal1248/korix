"""Controller-only read-only logical SQLite baseline check, not a volume hash.

A fixture digest is returned only after schema closure, every original row and
absence of extra rows/objects/files are checked. SQLite file layout, pragmas and
all possible backend state are not covered; this alone cannot enable retries.
"""
import json
import os
import re
import sqlite3
import sys
import urllib.parse

path, raw = sys.argv[1:3]
f = json.loads(raw)
identifier = re.compile(r'^[a-z][a-z0-9_]{0,62}$')
def quoted(name):
    if not identifier.fullmatch(name) or name.startswith('sqlite_'):
        raise ValueError('identifier')
    return '"' + name + '"'
try:
    if os.path.islink(path) or not os.path.isfile(path):
        raise ValueError('database unavailable')
    if sorted(os.listdir(os.path.dirname(path))) != [os.path.basename(path)]:
        raise ValueError('extra volume files')
    expected = sqlite3.connect(':memory:')
    for table in f['tables']:
        primary = [c for c in table['columns'] if c['primary_key']]
        columns = []
        for c in table['columns']:
            if c['type'] not in ('TEXT', 'INTEGER', 'REAL'):
                raise ValueError('column type')
            columns.append(quoted(c['name'])+' '+c['type']+(' PRIMARY KEY' if c['primary_key'] and len(primary)==1 else ' NOT NULL' if c['primary_key'] else ''))
        if len(primary)>1:
            columns.append('PRIMARY KEY ('+','.join(quoted(c['name']) for c in primary)+')')
        expected.execute('CREATE TABLE '+quoted(table['name'])+' ('+','.join(columns)+')')
    actual = sqlite3.connect('file:'+urllib.parse.quote(path,safe='/')+'?mode=ro',uri=True,timeout=2)
    actual.execute('PRAGMA query_only=ON')
    actual.execute('BEGIN')
    passed = actual.execute('PRAGMA integrity_check').fetchall()==[('ok',)]
    schema = 'SELECT type,name,tbl_name,sql FROM sqlite_master ORDER BY type,name'
    passed = passed and actual.execute(schema).fetchall()==expected.execute(schema).fetchall()
    for table in f['tables']:
        rows = actual.execute('SELECT * FROM '+quoted(table['name'])+' LIMIT ?', (len(table['rows'])+1,)).fetchall()
        def norm(row):
            return tuple(float(v) if v is not None and c['type']=='REAL' else v for v,c in zip(row,table['columns']))
        passed = passed and sorted(map(norm,rows),key=repr)==sorted(map(norm,table['rows']),key=repr)
    actual.rollback()
    actual.close()
    expected.close()
    print(json.dumps({'verified':True,'passed':passed}))
except (OSError,sqlite3.Error,ValueError,KeyError,TypeError):
    print(json.dumps({'verified':False,'passed':False}))
    sys.exit(2)
