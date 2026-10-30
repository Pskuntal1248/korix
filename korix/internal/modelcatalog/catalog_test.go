package modelcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const fixture = `{"data":[{"id":"vendor/test","name":"Test model","context_length":32000,"supported_parameters":["tools","tool_choice","max_tokens"],"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.00000025","completion":"0.000001"}}],"total_count":1,"links":{"next":null}}`

func TestExactPriceAndCandidateNotExecutionPermission(t *testing.T) {
	s, e := Parse(strings.NewReader(fixture), time.Now())
	if e != nil {
		t.Fatal(e)
	}
	m := s.Models[0]
	if !m.Candidate || m.Selectable || m.Price.InputUSDPerMillion != "0.25000000" || m.Price.OutputUSDPerMillion != "1.00000000" || m.Reliability != "unverified" {
		t.Fatal(m)
	}
}
func TestUnsupportedMissingConditionalAndPagination(t *testing.T) {
	for _, f := range []string{strings.Replace(fixture, `"tools",`, "", 1), strings.Replace(fixture, `"completion":"0.000001"`, `"completion":"-1"`, 1), strings.Replace(fixture, `"prompt":"0.00000025"`, `"overrides":[{"prompt":"0.1"}],"prompt":"0.00000025"`, 1), strings.Replace(fixture, `"context_length":32000`, `"reasoning":{"mandatory":true},"context_length":32000`, 1)} {
		s, e := Parse(strings.NewReader(f), time.Now())
		if e != nil || s.Models[0].Candidate {
			t.Fatal(s, e)
		}
	}
	if _, e := Parse(strings.NewReader(strings.Replace(fixture, `"next":null`, `"next":"/next"`, 1)), time.Now()); e == nil {
		t.Fatal("partial page accepted")
	}
}

type fake struct {
	calls int
	err   error
}

func (f *fake) Fetch(context.Context) (Snapshot, error) {
	f.calls++
	if f.err != nil {
		return Snapshot{}, f.err
	}
	return Parse(strings.NewReader(fixture), time.Now())
}
func TestCacheSearchAndUnavailableNotStaleSuccess(t *testing.T) {
	f := &fake{}
	c := &Cache{Adapter: f}
	s, e := c.Get(context.Background(), "TEST", true)
	if e != nil || len(s.Models) != 1 {
		t.Fatal(s, e)
	}
	s, _ = c.Get(context.Background(), "no match", false)
	if len(s.Models) != 0 || f.calls != 1 {
		t.Fatal(s, f.calls)
	}
	c.value.ExpiresAt = time.Now().Add(-time.Second)
	f.err = errors.New("fail")
	if _, e = c.Get(context.Background(), "", false); e == nil {
		t.Fatal("stale served as verified")
	}
	b, _ := json.Marshal(Contract())
	if strings.Contains(string(b), "sk-") {
		t.Fatal("secret-shaped default")
	}
}
