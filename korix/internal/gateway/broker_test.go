package gateway

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeBroker struct {
	mu      sync.Mutex
	prompts []string
	reply   string
	err     error
	delay   time.Duration
}

func (f *fakeBroker) Complete(ctx context.Context, p string) (string, error) {
	f.mu.Lock()
	f.prompts = append(f.prompts, p)
	f.mu.Unlock()
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return f.reply, f.err
}

func llmSrv(t *testing.T, l Limits, b Broker) (*Server, *[]string) {
	t.Helper()
	p, err := NewPolicy([]string{"get_env", "set_env", "llm", "submit"}, nil, l)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	var mu sync.Mutex
	return &Server{Policy: p, Exec: &fakeExec{env: map[string]string{}}, Broker: b,
		Audit: func(s string) { mu.Lock(); lines = append(lines, s); mu.Unlock() }}, &lines
}

func TestLLMAnswersAndAuditsOnlySize(t *testing.T) {
	b := &fakeBroker{reply: "hello"}
	s, lines := llmSrv(t, Limits{}, b)
	code, r := s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "SECRET-PROMPT-TEXT"}})
	if code != 200 || r.Output != "hello" {
		t.Fatalf("got %d %+v", code, r)
	}
	if strings.Contains(strings.Join(*lines, "\n"), "SECRET-PROMPT-TEXT") {
		t.Fatal("prompt text reached the audit log")
	}
}

func TestLLMRefusesExtraArgsAndOversizePrompt(t *testing.T) {
	b := &fakeBroker{}
	s, _ := llmSrv(t, Limits{MaxPrompt: 10}, b)
	for _, a := range []map[string]string{
		{"prompt": "hi", "model": "other"},
		{"prompt": "hi", "endpoint": "http://evil"},
		{"prompt": strings.Repeat("x", 11)},
		{"prompt": "  "},
	} {
		if code, _ := s.Do(context.Background(), Request{Tool: "llm", Args: a}); code != http.StatusForbidden {
			t.Errorf("%v: got %d", a, code)
		}
	}
	if len(b.prompts) != 0 {
		t.Fatal("a refused call reached the broker")
	}
}

func TestLLMBudgetStopsAtTheCap(t *testing.T) {
	b := &fakeBroker{reply: "ok"}
	s, _ := llmSrv(t, Limits{MaxLLMCalls: 2}, b)
	var codes []int
	for i := 0; i < 4; i++ {
		c, _ := s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "p"}})
		codes = append(codes, c)
	}
	if codes[0] != 200 || codes[1] != 200 || codes[2] != 429 || codes[3] != 429 || len(b.prompts) != 2 {
		t.Fatalf("codes %v, broker saw %d", codes, len(b.prompts))
	}
}

func TestLLMErrorIsGenericAndScrubbedInAudit(t *testing.T) {
	b := &fakeBroker{err: errors.New("401 from provider: Bearer sk-abcdefghijkl123 key=hunter2")}
	s, lines := llmSrv(t, Limits{}, b)
	_, r := s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "p"}})
	if strings.Contains(r.Error, "sk-") || strings.Contains(r.Error, "provider") {
		t.Fatalf("agent saw detail: %q", r.Error)
	}
	all := strings.Join(*lines, "\n")
	if strings.Contains(all, "sk-abcdefghijkl123") || strings.Contains(all, "hunter2") {
		t.Fatalf("audit kept a secret-shaped value: %q", all)
	}
}

func TestLLMWithoutBrokerIsNotBuilt(t *testing.T) {
	s, _ := llmSrv(t, Limits{}, nil)
	if c, _ := s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "p"}}); c != http.StatusNotImplemented {
		t.Fatalf("got %d", c)
	}
}

func TestLLMTimeoutCancelsTheBrokerCall(t *testing.T) {
	b := &fakeBroker{reply: "late", delay: 2 * time.Second}
	s, _ := llmSrv(t, Limits{CallTimeout: 50 * time.Millisecond}, b)
	start := time.Now()
	c, _ := s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "p"}})
	if c != http.StatusBadGateway || time.Since(start) > time.Second {
		t.Fatalf("code %d after %v", c, time.Since(start))
	}
}

// A submit racing an in-flight llm call must wait for it (one lock), and
// nothing may run after submit.
func TestSubmitWaitsForInFlightCallAndNothingRunsAfter(t *testing.T) {
	b := &fakeBroker{reply: "r", delay: 150 * time.Millisecond}
	s, _ := llmSrv(t, Limits{}, b)
	var wg sync.WaitGroup
	var llmCode, subCode int
	wg.Add(1)
	go func() {
		defer wg.Done()
		llmCode, _ = s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "p"}})
	}()
	time.Sleep(30 * time.Millisecond)
	subCode, _ = s.Do(context.Background(), Request{Tool: "submit"})
	wg.Wait()
	if llmCode != 200 || subCode != 200 {
		t.Fatalf("llm %d submit %d", llmCode, subCode)
	}
	if c, _ := s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "p"}}); c != http.StatusGone {
		t.Fatalf("after submit got %d", c)
	}
	if len(b.prompts) != 1 {
		t.Fatalf("broker calls %d", len(b.prompts))
	}
}

func TestStreamCountsMalformedLinesAgainstBudget(t *testing.T) {
	s, _ := llmSrv(t, Limits{MaxCalls: 3}, &fakeBroker{})
	in := strings.NewReader("garbage\n{\"tool\":\"x\",\"bogus\":1}\n{\"tool\":\"get_env\"}\n{\"tool\":\"get_env\"}\n")
	var out bytes.Buffer
	_ = s.ServeStream(context.Background(), in, &out)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 || !strings.Contains(lines[3], "budget") {
		t.Fatalf("responses: %q", out.String())
	}
}

func TestScrubMasksCredentialShapes(t *testing.T) {
	for _, in := range []string{"Bearer abc.def", "sk-1234567890abcdef", "token=xyz", strings.Repeat("a", 40)} {
		if got := Scrub("x " + in + " y"); strings.Contains(got, in) {
			t.Errorf("%q not scrubbed: %q", in, got)
		}
	}
}
