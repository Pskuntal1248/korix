"""Fixed in-container SQLite adapter. JSON data only, no caller SQL/scripts.

Destination must be supplied by the controller after run-owned-volume/path
admission. This script alone does not establish container/volume ownership.
"""
import json
import os
import re
import sqlite3
import sys
import urllib.parse

fixture = json.loads(sys.argv[2])
path = sys.argv[1]
if fixture.get("api_version") != "korix/sqlite-fixture-v1alpha1":
    raise ValueError("fixture version")
identifier = re.compile(r"^[a-z][a-z0-9_]{0,62}$")
def quoted(name):
    if not identifier.fullmatch(name) or name.startswith("sqlite_"):
        raise ValueError("identifier")
    return '"' + name + '"'

# No overwrite/reset of an existing DB: every attempt must seed a new run-owned
# volume. Existing file means the fresh-state assumption is false.
if os.listdir(os.path.dirname(path)):
    raise ValueError("seed volume is not empty")
fd = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
os.close(fd)
try:
    con = sqlite3.connect(path, isolation_level=None)
    con.execute("BEGIN IMMEDIATE")
    count = 0
    for table in fixture["tables"]:
        cols = []
        primary = [c for c in table["columns"] if c["primary_key"]]
        for col in table["columns"]:
            if col["type"] not in ("TEXT", "INTEGER", "REAL"):
                raise ValueError("type")
            cols.append(quoted(col["name"]) + " " + col["type"] + (" PRIMARY KEY" if col["primary_key"] and len(primary) == 1 else " NOT NULL" if col["primary_key"] else ""))
        if len(primary) > 1:
            cols.append("PRIMARY KEY (" + ",".join(quoted(c["name"]) for c in primary) + ")")
        con.execute("CREATE TABLE " + quoted(table["name"]) + " (" + ",".join(cols) + ")")
        insert = "INSERT INTO " + quoted(table["name"]) + " VALUES (" + ",".join("?" for _ in table["columns"]) + ")"
        con.executemany(insert, table["rows"])
        actual = con.execute("SELECT count(*) FROM " + quoted(table["name"])).fetchone()[0]
        if actual != len(table["rows"]):
            raise ValueError("seed row count mismatch")
        count += actual
    con.execute("COMMIT")
    if con.execute("PRAGMA integrity_check").fetchall() != [("ok",)]:
        raise ValueError("integrity check failed")
    con.close()
    # Reopen separately and compare every cell, not merely count or integrity.
    # This is seed-time readback, NOT a post-fault preservation oracle.
    con = sqlite3.connect("file:" + urllib.parse.quote(path,safe="/") + "?mode=ro", uri=True)
    for table in fixture["tables"]:
        actual = con.execute("SELECT * FROM " + quoted(table["name"])).fetchall()
        def normalized(row):
            return tuple(float(v) if v is not None and c["type"] == "REAL" else v for v,c in zip(row, table["columns"]))
        # repr distinguishes NULL/string and provides deterministic multiset order.
        if sorted(map(normalized, actual), key=repr) != sorted(map(normalized, table["rows"]), key=repr):
            raise ValueError("seed content mismatch")
    con.close()
    print(json.dumps({"seeded": True, "rows": count, "integrity": "ok", "content_verified": True}))
except BaseException:
    try:
        con.close()
    except NameError:
        pass
    # Do not hide the failed attempted file by deleting it/retrying. The owner
    # must tear down the run-owned volume; an interrupted seed is never fresh.
    raise
