package datagen

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func happyPlan(t *testing.T) Plan {
	t.Helper()
	p := BuildPlan(parse(t), 3) // user(id PK), post(author_id FK -> user.id)
	if len(p.Blockers) != 0 {
		t.Fatalf("happy plan must be unblocked: %v", p.Blockers)
	}
	return p
}

func happyRows() RowSet {
	return RowSet{
		"user": {
			{"id": float64(1), "username": "ana", "password": "pw1"},
			{"id": float64(2), "username": "bob", "password": "pw2"},
			{"id": float64(3), "username": "cyd", "password": "pw3"},
		},
		"post": {
			{"id": float64(1), "author_id": float64(1), "created": "2026-01-01", "title": "t1", "body": "b1"},
			{"id": float64(2), "author_id": float64(3), "created": "2026-01-02", "title": "t2", "body": "b2"},
			{"id": float64(3), "author_id": float64(2), "created": "2026-01-03", "title": "t3", "body": "b3"},
		},
	}
}

func TestValidateLoadHappy(t *testing.T) {
	ls, err := ValidateLoad(happyPlan(t), happyRows(), true)
	if err != nil {
		t.Fatalf("happy load must validate: %v", err)
	}
	if len(ls.Inserts) != 2 || ls.Inserts[0].Table != "user" || ls.Inserts[1].Table != "post" {
		t.Fatalf("insert order parent-first: %+v", ls.Inserts)
	}
	if ls.Inserts[0].Rows[0][0] != int64(1) {
		t.Fatalf("Row Number normalized to int64: %#v", ls.Inserts[0].Rows[0][0])
	}
}

func TestValidateLoadRefusesUnconfirmedSurrogate(t *testing.T) {
	if _, err := ValidateLoad(happyPlan(t), happyRows(), false); err == nil ||
		!strings.Contains(err.Error(), "surrogate key not confirmed") {
		t.Fatalf("unconfirmed surrogate must refuse: %v", err)
	}
}

func TestValidateLoadRefusesBlockedPlan(t *testing.T) {
	p := happyPlan(t)
	p.Blockers = append(p.Blockers, "user.username unmapped: x")
	if _, err := ValidateLoad(p, happyRows(), true); err == nil ||
		!strings.Contains(err.Error(), "unresolved blockers") {
		t.Fatalf("blocked plan must refuse: %v", err)
	}
}

func TestValidateLoadRefusesUnknownPrecondition(t *testing.T) {
	p := happyPlan(t)
	p.Preconditions = append(p.Preconditions, Precondition{Kind: "owner_said_fine", Table: "user", Check: "trust me"})
	if _, err := ValidateLoad(p, happyRows(), true); err == nil ||
		!strings.Contains(err.Error(), "unknown precondition kind") {
		t.Fatalf("unknown precondition must refuse: %v", err)
	}
}

func TestValidateLoadRefusesRowCountMismatch(t *testing.T) {
	rows := happyRows()
	rows["user"] = rows["user"][:2]
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "approved 3 rows, 2 supplied") {
		t.Fatalf("row-count mismatch must refuse: %v", err)
	}
}

func TestValidateLoadRefusesMissingTable(t *testing.T) {
	rows := happyRows()
	delete(rows, "post")
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "no generated rows supplied") {
		t.Fatalf("missing table must refuse: %v", err)
	}
}

func TestValidateLoadRefusesMissingColumn(t *testing.T) {
	rows := happyRows()
	delete(rows["user"][1], "username")
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "column username missing or null") {
		t.Fatalf("missing column must refuse: %v", err)
	}
}

func TestValidateLoadRefusesNonIntegerRowNumber(t *testing.T) {
	rows := happyRows()
	rows["user"][0]["id"] = 1.5
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "not an integer") {
		t.Fatalf("non-integer Row Number must refuse: %v", err)
	}
}

func TestValidateLoadRefusesDuplicatePK(t *testing.T) {
	rows := happyRows()
	rows["user"][2]["id"] = float64(1)
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate PK must refuse: %v", err)
	}
}

func TestValidateLoadRefusesPKOutOfRange(t *testing.T) {
	rows := happyRows()
	rows["user"][2]["id"] = float64(4)
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "outside 1..3") {
		t.Fatalf("out-of-range PK must refuse: %v", err)
	}
}

func TestValidateLoadRefusesFKOutsideParentSet(t *testing.T) {
	rows := happyRows()
	rows["post"][0]["author_id"] = float64(7) // within no generated parent key
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "not in parent user key set") {
		t.Fatalf("FK outside parent set must refuse: %v", err)
	}
}

func TestValidateLoadRefusesNullValue(t *testing.T) {
	rows := happyRows()
	rows["post"][0]["body"] = nil
	if _, err := ValidateLoad(happyPlan(t), rows, true); err == nil ||
		!strings.Contains(err.Error(), "missing or null") {
		t.Fatalf("null value must refuse: %v", err)
	}
}

// GenerateRows contract tests for the reviewed-plan -> fetch -> validate ->
// load linkage. Fetch is injected: no network, key or schema disclosure
// happens in this package.
func TestGenerateRowsHappy(t *testing.T) {
	p := happyPlan(t)
	fetches := 0
	rs, ls, err := GenerateRows(context.Background(), p, func(_ context.Context, body []byte) ([]map[string]any, error) {
		fetches++
		var req Request
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatal(err)
		}
		if req.Table == "user" {
			return []map[string]any{
				{"id": 1, "username": "a", "password": "p1"},
				{"id": 2, "username": "b", "password": "p2"},
				{"id": 3, "username": "c", "password": "p3"},
			}, nil
		}
		return []map[string]any{
			{"id": 1, "author_id": 1, "created": "d", "title": "t1", "body": "b1"},
			{"id": 2, "author_id": 2, "created": "d", "title": "t2", "body": "b2"},
			{"id": 3, "author_id": 3, "created": "d", "title": "t3", "body": "b3"},
		}, nil
	}, true)
	if err != nil {
		t.Fatalf("valid generated rows must produce a load script: %v", err)
	}
	if fetches != 2 || len(rs) != 2 || len(ls.Inserts) != 2 {
		t.Fatalf("fetches=%d rs=%d inserts=%d", fetches, len(rs), len(ls.Inserts))
	}
}

func TestGenerateRowsRefusesBlockedPlan(t *testing.T) {
	p := happyPlan(t)
	p.Blockers = append(p.Blockers, "unmapped field")
	if _, _, err := GenerateRows(context.Background(), p, func(context.Context, []byte) ([]map[string]any, error) {
		return nil, nil
	}, true); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("blocked plan must refuse before any fetch: %v", err)
	}
}

func TestGenerateRowsRefusesBadFetchData(t *testing.T) {
	p := happyPlan(t)
	_, _, err := GenerateRows(context.Background(), p, func(_ context.Context, body []byte) ([]map[string]any, error) {
		var req Request
		_ = json.Unmarshal(body, &req)
		if req.Table == "user" {
			return []map[string]any{{"id": 1, "username": "a", "password": "p"}}, nil // wrong count
		}
		return nil, nil
	}, true)
	if err == nil || !strings.Contains(err.Error(), "approved 3 rows") {
		t.Fatalf("invalid generated data must fail validation, not load: %v", err)
	}
}

func TestGenerateRowsRefusesWithoutSurrogateConfirm(t *testing.T) {
	p := happyPlan(t)
	_, _, err := GenerateRows(context.Background(), p, func(_ context.Context, body []byte) ([]map[string]any, error) {
		return []map[string]any{}, nil
	}, false)
	if err == nil || !strings.Contains(err.Error(), "surrogate") {
		t.Fatalf("unconfirmed surrogate must refuse: %v", err)
	}
}

func TestGenerateRowsRefusesNilFetch(t *testing.T) {
	p := happyPlan(t)
	if _, _, err := GenerateRows(context.Background(), p, nil, true); err == nil {
		t.Fatal("nil fetch must refuse")
	}
}
