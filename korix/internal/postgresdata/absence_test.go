package postgresdata

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"strings"
	"testing"
)

func TestFreshIdentityAbsenceCompositeAndMalformed(t *testing.T) {
	p, e := dataseed.Parse(strings.NewReader(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"part","type":"TEXT","primary_key":true}],"rows":[[2,"O'Reilly"],[3,"other"]]}]}`))
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		out         string
		absent, err bool
	}{{"0\n0", true, false}, {"1\n0", false, false}, {"0", false, true}, {"t\nf", false, true}, {"0\n2", false, true}} {
		absent, e := VerifyAbsentIdentities(context.Background(), p, func(_ context.Context, sql string) (string, error) {
			if !strings.Contains(sql, `"id" IS NOT DISTINCT FROM 2 AND "part" IS NOT DISTINCT FROM 'O''Reilly'`) || strings.Contains(sql, "DELETE") {
				t.Fatal(sql)
			}
			return v.out, nil
		})
		if absent != v.absent || (e != nil) != v.err {
			t.Fatal(v, absent, e)
		}
	}
}
