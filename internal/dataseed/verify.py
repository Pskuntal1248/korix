"""Fixed read-only fixture oracle, never creates/restores/repairs a database."""
import json
import os
import re
import sqlite3
import sys
import urllib.parse

path, raw = sys.argv[1:3]
fixture = json.loads(raw)
identifier = re.compile(r'^[a-z][a-z0-9_]{0,62}$')
def quoted(name):
    if not identifier.fullmatch(name) or name.startswith('sqlite_'):
        raise ValueError('identifier')
    return '"' + name + '"'
try:
    if os.path.islink(path) or not os.path.isfile(path):
        raise ValueError('database unavailable')
    con = sqlite3.connect('file:' + urllib.parse.quote(path, safe='/') + '?mode=ro', uri=True, timeout=2)
    con.execute('PRAGMA query_only=ON')
    con.execute('BEGIN')
    passed = con.execute('PRAGMA integrity_check').fetchall() == [('ok',)]
    checked = 0
    for table in fixture['tables']:
        schema = con.execute('PRAGMA table_info(' + quoted(table['name']) + ')').fetchall()
        expected = [(c['name'], c['type'], int(c['primary_key'])) for c in table['columns']]
        actual = [(r[1], r[2].upper(), r[5]) for r in schema]
        if actual != expected:
            passed = False
            continue
        # Bound result memory/time for unrelated appended work. Extra records
        # fail this exact-fixture oracle; acknowledged new work needs its own policy.
        rows = con.execute('SELECT * FROM ' + quoted(table['name']) + ' LIMIT ?', (len(table['rows']) + 1,)).fetchall()
        def normalized(row):
            return tuple(float(v) if v is not None and c['type'] == 'REAL' else v for v,c in zip(row, table['columns']))
        passed = passed and sorted(map(normalized, rows), key=repr) == sorted(map(normalized, table['rows']), key=repr)
        checked += 1
    con.rollback()
    con.close()
    print(json.dumps({'verified': True, 'passed': passed, 'tables_checked': checked}))
except (OSError, sqlite3.Error, ValueError, KeyError, TypeError):
    # No database names, records or exception text in evidence/model output.
    print(json.dumps({'verified': False, 'passed': False, 'tables_checked': 0}))
    sys.exit(2)
