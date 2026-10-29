package schemadisc

import (
	"strings"
	"testing"
)

const flaskrDDL = `
CREATE TABLE user (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT UNIQUE NOT NULL,
  password TEXT NOT NULL
);
CREATE TABLE post (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  author_id INTEGER NOT NULL,
  created TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  FOREIGN KEY (author_id) REFERENCES user (id)
);
`

func TestFlaskrDescriptor(t *testing.T) {
	d := Parse(map[string]string{"flaskr/schema.sql": flaskrDDL})
	if len(d.Tables) != 2 {
		t.Fatalf("tables %v", d.Tables)
	}
	post := d.Tables[0]
	if post.Name != "post" {
		post = d.Tables[1]
	}
	var author *Column
	for i := range post.Columns {
		if post.Columns[i].Name == "author_id" {
			author = &post.Columns[i]
		}
	}
	if author == nil || author.RefTable != "user" || author.RefCol != "id" || author.Nullable {
		t.Fatalf("author_id %+v", author)
	}
	fks := d.ForeignKeys()
	if len(fks) != 1 || fks[0] != [2]string{"post.author_id", "user.id"} {
		t.Fatalf("fks %v", fks)
	}
	if len(d.Issues) != 0 {
		t.Fatalf("issues %v", d.Issues)
	}
}

func TestTableLevelPrimaryKey(t *testing.T) {
	d := Parse(map[string]string{"s.sql": "CREATE TABLE m (a INT, b TEXT, PRIMARY KEY (a));"})
	if len(d.Tables) != 1 || !d.Tables[0].Columns[0].Primary {
		t.Fatalf("%+v", d.Tables)
	}
}

func TestNoDDLIsAnIssueNotAGuess(t *testing.T) {
	d := Parse(map[string]string{"notes.sql": "-- nothing here\n"})
	if len(d.Tables) != 0 || len(d.Issues) != 1 {
		t.Fatalf("%+v", d)
	}
}

func TestTruncationReported(t *testing.T) {
	big := strings.Repeat("-- pad\n", maxDDLBytes/7) + "CREATE TABLE t (id INTEGER PRIMARY KEY);"
	d := Parse(map[string]string{"big.sql": big})
	found := false
	for _, i := range d.Issues {
		if strings.Contains(i, "truncated") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no truncation issue: %v", d.Issues)
	}
}

func TestDecimalAndCheckSurvive(t *testing.T) {
	d := Parse(map[string]string{"m.sql": "CREATE TABLE p (id INTEGER PRIMARY KEY, price DECIMAL(10,2) NOT NULL, qty INT CHECK (qty > 0));"})
	if len(d.Tables) != 1 || len(d.Tables[0].Columns) != 3 {
		t.Fatalf("%+v", d.Tables)
	}
	if d.Tables[0].Columns[1].Type != "DECIMAL(10,2)" {
		t.Fatalf("type %q", d.Tables[0].Columns[1].Type)
	}
}
