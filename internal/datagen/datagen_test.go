package datagen

import (
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/schemadisc"
)

const plainDDL = `
CREATE TABLE user (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL,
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

// parse returns the constraint-free happy-path schema. The flaskr DDL above
// carries UNIQUE(username) and now exercises the constraint-blocking path.
func parse(t *testing.T) schemadisc.Descriptor {
	t.Helper()
	return schemadisc.Parse(map[string]string{"schema.sql": plainDDL})
}

func TestFlaskrUniqueConstraintBlocks(t *testing.T) {
	p := BuildPlan(schemadisc.Parse(map[string]string{"schema.sql": flaskrDDL}), 5)
	if p.Requests() != nil {
		t.Fatal("flaskr UNIQUE(username) is unmodeled and must block automatic generation")
	}
	if !strings.Contains(strings.Join(p.Blockers, " "), "UNIQUE(username)") {
		t.Fatalf("blocker names the constraint: %v", p.Blockers)
	}
}

func TestPlanOrdersParentsBeforeChildren(t *testing.T) {
	p := BuildPlan(parse(t), 10)
	if len(p.Tables) != 2 || p.Tables[0].Table != "user" || p.Tables[1].Table != "post" {
		t.Fatalf("parents must generate first: %+v", p.Tables)
	}
	if p.Tables[0].Rows != 10 || p.Tables[1].Rows != 10 {
		t.Fatal("row count must apply to every table")
	}
}

func TestEveryMappingIsUncertainAndReasoned(t *testing.T) {
	p := BuildPlan(parse(t), 0)
	for _, tb := range p.Tables {
		if tb.Rows != 25 {
			t.Fatal("zero rows must fall back to the small default sample")
		}
		for _, f := range tb.Fields {
			if f.Certain {
				t.Fatalf("inferred mappings are never certain: %+v", f)
			}
			if f.Reason == "" {
				t.Fatalf("every field carries its evidence: %+v", f)
			}
		}
	}
}

func TestKnownColumnsMapByName(t *testing.T) {
	p := BuildPlan(parse(t), 5)
	post := p.Tables[1]
	want := map[string]string{"id": "Row Number", "created": "Datetime", "title": "Catch Phrase", "body": "Paragraphs"}
	for _, f := range post.Fields {
		if w, ok := want[f.Name]; ok && f.Type != w {
			t.Fatalf("column %s: want %s, got %s", f.Name, w, f.Type)
		}
	}
	user := p.Tables[0]
	for _, f := range user.Fields {
		if f.Name == "username" && f.Type != "Username" {
			t.Fatalf("username hint: %+v", f)
		}
	}
}

func TestForeignKeyMapsToParentRowRange(t *testing.T) {
	p := BuildPlan(parse(t), 7)
	for _, f := range p.Tables[1].Fields {
		if f.Name == "author_id" {
			if f.Type != "Number" || f.Params["min"] != 1 || f.Params["max"] != 7 {
				t.Fatalf("a resolvable foreign key maps to the parent row range: %+v", f)
			}
			if !strings.Contains(f.Reason, "Row Number") {
				t.Fatalf("the mapping must state its exact validity conditions: %+v", f)
			}
		}
	}
}

func TestMissingParentFailsClosedAndBlocks(t *testing.T) {
	d := schemadisc.Parse(map[string]string{"s.sql": "CREATE TABLE c (id INTEGER PRIMARY KEY, p_id INTEGER NOT NULL, FOREIGN KEY (p_id) REFERENCES missing (id));"})
	p := BuildPlan(d, 5)
	f := p.Tables[0].Fields[1]
	if f.Type != "" || !strings.Contains(f.Reason, "parent missing") {
		t.Fatalf("a dangling reference must generate nothing: %+v", f)
	}
	if len(p.Blockers) == 0 || p.Requests() != nil {
		t.Fatalf("an unresolved reference must block the request set: %v", p.Blockers)
	}
}

func TestNullableAndSelfForeignKeysFailClosed(t *testing.T) {
	d := schemadisc.Parse(map[string]string{"s.sql": `
CREATE TABLE n (id INTEGER PRIMARY KEY, parent_id INTEGER, FOREIGN KEY (parent_id) REFERENCES n (id));
CREATE TABLE m (id INTEGER PRIMARY KEY, n_id INTEGER, FOREIGN KEY (n_id) REFERENCES n (id));`})
	p := BuildPlan(d, 5)
	if p.Requests() != nil {
		t.Fatal("self and nullable references must block generation")
	}
	joined := strings.Join(p.Blockers, " ")
	if !strings.Contains(joined, "self-referencing") || !strings.Contains(joined, "nullable") {
		t.Fatalf("both unsupported shapes must be named: %v", p.Blockers)
	}
}

func TestCompositeAndTextPrimaryKeysFailClosed(t *testing.T) {
	d := schemadisc.Parse(map[string]string{"s.sql": `
CREATE TABLE c (a INTEGER, b INTEGER, v TEXT, PRIMARY KEY (a, b));
CREATE TABLE x (id TEXT PRIMARY KEY, v TEXT);`})
	p := BuildPlan(d, 5)
	if p.Requests() != nil {
		t.Fatal("composite and text primary keys must block generation")
	}
	joined := strings.Join(p.Blockers, " ")
	if strings.Count(joined, "composite or non-integer") != 3 {
		t.Fatalf("every unsupported key column must be named: %v", p.Blockers)
	}
}

func TestRequestsUseInlineGenerateCalls(t *testing.T) {
	p := BuildPlan(parse(t), 3)
	reqs := p.Requests()
	if len(reqs) != 2 || reqs[0].Table != "user" || reqs[1].Table != "post" {
		t.Fatalf("one inline request per table in dependency order: %+v", reqs)
	}
	for _, r := range reqs {
		if r.Method != "POST" || r.URL != "https://api.mockaroo.com/api/generate.sql" || r.Count != 3 {
			t.Fatalf("documented inline generate shape: %+v", r)
		}
		if len(r.Fields) == 0 {
			t.Fatal("fields ride inline in the request body; no saved-schema upload")
		}
	}
	joined := strings.Join(p.Limits, " ")
	if !strings.Contains(joined, "still disclose") {
		t.Fatalf("limits must state that inline bodies still disclose the schema: %v", p.Limits)
	}
}

func TestRowClampIsReported(t *testing.T) {
	p := BuildPlan(parse(t), maxRowsPerTable+1)
	if len(p.Issues) == 0 || !strings.Contains(p.Issues[0], "clamped") {
		t.Fatalf("clamping must be reported: %v", p.Issues)
	}
	for _, tb := range p.Tables {
		if tb.Rows != maxRowsPerTable {
			t.Fatal("rows must be clamped")
		}
	}
}

func TestUnsupportedTypeIsNotGuessed(t *testing.T) {
	d := schemadisc.Parse(map[string]string{"s.sql": "CREATE TABLE t (id INTEGER PRIMARY KEY, payload BLOB);"})
	p := BuildPlan(d, 5)
	for _, f := range p.Tables[0].Fields {
		if f.Name == "payload" && (f.Type != "" || !strings.Contains(f.Reason, "unsupported")) {
			t.Fatalf("unsupported types stay unmapped with a reason: %+v", f)
		}
	}
}

func TestCycleIsReportedNotSilentlyResolved(t *testing.T) {
	d := schemadisc.Parse(map[string]string{"s.sql": `
CREATE TABLE a (id INTEGER PRIMARY KEY, b_id INTEGER, FOREIGN KEY (b_id) REFERENCES b (id));
CREATE TABLE b (id INTEGER PRIMARY KEY, a_id INTEGER, FOREIGN KEY (a_id) REFERENCES a (id));`})
	p := BuildPlan(d, 5)
	joined := strings.Join(p.Blockers, " ")
	if !strings.Contains(joined, "cycle") {
		t.Fatalf("a foreign-key cycle must be a blocker: %v", p.Blockers)
	}
	if p.Requests() != nil {
		t.Fatal("a cycle blocks the request set; alphabetical order is not an executable resolution")
	}
	if len(p.Tables) != 2 {
		t.Fatal("all tables must still appear in the plan")
	}
}

func TestLimitsCarryNoUploadNoKey(t *testing.T) {
	p := BuildPlan(parse(t), 5)
	joined := strings.Join(p.Limits, " ")
	for _, want := range []string{"no API call", "never stored or committed", "certain:false", "fresh empty", "unmodeled behavior"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("limits must carry %q: %v", want, p.Limits)
		}
	}
}

func TestConstraintsBlockAutomaticLoading(t *testing.T) {
	d := schemadisc.Parse(map[string]string{"s.sql": "CREATE TABLE u (id INTEGER PRIMARY KEY, email TEXT UNIQUE NOT NULL, age INTEGER CHECK (age > 0));"})
	if len(d.Tables[0].Constraints) != 2 {
		t.Fatalf("UNIQUE and CHECK must surface as constraints: %+v", d.Tables[0].Constraints)
	}
	p := BuildPlan(d, 5)
	if p.Requests() != nil {
		t.Fatal("unmodeled constraints must block the request set")
	}
	joined := strings.Join(p.Blockers, " ")
	if !strings.Contains(joined, "UNIQUE(email)") || !strings.Contains(joined, "CHECK") {
		t.Fatalf("each constraint must be named: %v", p.Blockers)
	}
}

func TestUnparsedDDLIsVisibleAndBlocks(t *testing.T) {
	d := schemadisc.Parse(map[string]string{"s.sql": "CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT, EXCLUDE USING gist (v WITH &&));"})
	if len(d.Tables[0].Constraints) == 0 || !strings.Contains(d.Tables[0].Constraints[0], "EXCLUDE") {
		t.Fatalf("skipped DDL clauses must surface as constraint text: %+v", d.Tables[0].Constraints)
	}
	if p := BuildPlan(d, 5); p.Requests() != nil {
		t.Fatal("unparsed DDL blocks automatic generation")
	}
}

func TestPreconditionsRideEveryRequest(t *testing.T) {
	p := BuildPlan(parse(t), 3)
	reqs := p.Requests()
	if reqs == nil {
		t.Fatalf("flaskr schema must stay generatable: %v", p.Blockers)
	}
	for _, r := range reqs {
		if len(r.Preconditions) != 2 {
			t.Fatalf("empty-target and surrogate-confirmation gates ride every request: %+v", r.Preconditions)
		}
		kinds := r.Preconditions[0].Kind + "," + r.Preconditions[1].Kind
		if kinds != "empty_target,surrogate_key_confirmed" {
			t.Fatalf("precondition kinds: %s", kinds)
		}
		if !strings.Contains(r.Preconditions[0].Check, "COUNT(*)") || !strings.Contains(r.Preconditions[0].Check, r.Table) {
			t.Fatalf("the empty-target check is an exact loader validation: %+v", r.Preconditions[0])
		}
	}
}
