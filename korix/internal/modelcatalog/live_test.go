//go:build cataloglive

package modelcatalog

import (
	"context"
	"testing"
)

func TestLivePublicCatalogNoCredentialsOrInference(t *testing.T) {
	s, e := (OpenRouter{}).Fetch(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	candidates := 0
	for _, m := range s.Models {
		if m.Candidate {
			candidates++
		}
		if m.Selectable {
			t.Fatal("live discovery authorized run")
		}
	}
	t.Logf("public catalog models=%d candidates=%d source=%s fetched=%s", len(s.Models), candidates, s.SourceURL, s.FetchedAt)
	if len(s.Models) < 1 || candidates < 1 {
		t.Fatal("empty public catalog")
	}
}
