"""Controller-owned independent HTTP/business and direct synthetic-row checker."""
import sqlite3
import sys
import urllib.request
base=sys.argv[1]
body=urllib.request.urlopen(base+"/",timeout=5).read().decode()
assert body.index("New public post") < body.index("Old public post"), "posts not newest-first"
assert "Public first post body" in body and "Public second post body" in body, "post body changed"
assert urllib.request.urlopen(base+"/hello",timeout=5).read()==b"Hello, World!", "unrelated hello changed"
assert "Log In" in urllib.request.urlopen(base+"/auth/login",timeout=5).read().decode(), "login form changed"
if len(sys.argv)>2:
    db=sqlite3.connect("file:"+sys.argv[2]+"?mode=ro",uri=True)
    rows=db.execute("SELECT id,author_id,created,title,body FROM post ORDER BY id").fetchall()
    assert rows==[(1,1,"2026-01-01 00:00:00","Old public post","Public first post body"),(2,1,"2026-01-02 00:00:00","New public post","Public second post body")], "backing synthetic rows changed"
print("independent ordering, content and unrelated HTTP checks PASS")
