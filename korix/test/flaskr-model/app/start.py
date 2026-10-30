"""Korix local test wrapper. Seeds synthetic data on each fresh container start.
This deliberate reset is NOT persistent database durability evidence.
"""
import os
from flaskr import create_app
from flaskr.db import get_db, init_db

app = create_app({"DATABASE": "/tmp/flaskr-e2e.sqlite", "SECRET_KEY": "public-synthetic-test-only"})
with app.app_context():
    init_db()
    db = get_db()
    db.execute("INSERT INTO user (id,username,password) VALUES (1,?,?)", ("public-test-author", "unused-no-login-in-this-test"))
    db.executemany("INSERT INTO post (id,author_id,created,title,body) VALUES (?,1,?,?,?)", [
        (1, "2026-01-01 00:00:00", "Old public post", "Public first post body"),
        (2, "2026-01-02 00:00:00", "New public post", "Public second post body"),
    ])
    db.commit()
if __name__ == "__main__":
    app.run(host="0.0.0.0", port=int(os.environ.get("TEST_PORT", "8080")), debug=False, use_reloader=False)
