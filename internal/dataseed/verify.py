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
        def normalized(row):
            return tuple(float(v) if v is not None and c['type'] == 'REAL' else v for v,c in zip(row, table['columns']))
        if policy == 'preserve-original':
            indices = [i for i,c in enumerate(table['columns']) if c['primary_key']]
            if len(indices) != 1 or table['columns'][indices[0]]['type'] == 'REAL':
                raise ValueError('stable identity required')
            index = indices[0]
            key = quoted(table['columns'][index]['name'])
            # Parameterized identity lookup, max two rows per original identity.
            # New identities are allowed but NOT asserted to be correct work.
            for expected_row in table['rows']:
                rows = con.execute('SELECT * FROM ' + quoted(table['name']) + ' WHERE ' + key + ' = ? LIMIT 2', (expected_row[index],)).fetchall()
                passed = passed and len(rows) == 1 and normalized(rows[0]) == normalized(expected_row)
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
