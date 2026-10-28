"""Fixed read-only fixture oracle, never creates/restores/repairs a database."""
import json
import os
import re
import sqlite3
import sys
import urllib.parse

path, raw = sys.argv[1:3]
fixture = json.loads(raw)
policy = sys.argv[3] if len(sys.argv) > 3 else "exact"
if policy not in ("exact", "preserve-original"):
    raise ValueError("verification policy")
absent = sys.argv[4] if len(sys.argv)>4 else ""
require_absent_rows = len(sys.argv)>5 and sys.argv[5]=="absent-rows"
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
        if table['name']==absent:
            passed=passed and schema==[]
            checked+=1
            continue
        ordinal = 0
        expected = []
        for col in table['columns']:
            if col['primary_key']:
                ordinal += 1
            expected.append((col['name'], col['type'], ordinal if col['primary_key'] else 0))
        actual = [(r[1], r[2].upper(), r[5]) for r in schema]
        if actual != expected:
            passed = False
            continue
        def normalized(row):
            return tuple(float(v) if v is not None and c['type'] == 'REAL' else v for v,c in zip(row, table['columns']))
        if policy == 'preserve-original':
            indices = [i for i,c in enumerate(table['columns']) if c['primary_key']]
            if not 1 <= len(indices) <= 4 or any(table['columns'][i]['type'] == 'REAL' for i in indices):
                raise ValueError('stable identity required')
            keys = ' AND '.join(quoted(table['columns'][i]['name']) + ' = ?' for i in indices)
            # Parameterized identity lookup, max two rows per original identity.
            # New identities are allowed but NOT asserted to be correct work.
            for expected_row in table['rows']:
                rows = con.execute('SELECT * FROM ' + quoted(table['name']) + ' WHERE ' + keys + ' LIMIT 2', tuple(expected_row[i] for i in indices)).fetchall()
                passed = passed and (len(rows)==0 if require_absent_rows else len(rows) == 1 and normalized(rows[0]) == normalized(expected_row))
        else:
            rows = con.execute('SELECT * FROM ' + quoted(table['name']) + ' LIMIT ?', (len(table['rows']) + 1,)).fetchall()
            passed = passed and sorted(map(normalized, rows), key=repr) == sorted(map(normalized, table['rows']), key=repr)
        checked += 1
    con.rollback()
    con.close()
    print(json.dumps({'verified': True, 'passed': passed, 'tables_checked': checked}))
except (OSError, sqlite3.Error, ValueError, KeyError, TypeError):
    # No database names, records or exception text in evidence/model output.
    print(json.dumps({'verified': False, 'passed': False, 'tables_checked': 0}))
    sys.exit(2)
