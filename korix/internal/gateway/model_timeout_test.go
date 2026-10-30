package gateway

import (
	"context"
	"testing"
	"time"
)

type deadlineBroker struct{ remaining time.Duration }

func (b *deadlineBroker) Complete(c context.Context, _ string) (string, error) {
	d, ok := c.Deadline()
	if !ok {
		panic("deadline missing")
	}
	b.remaining = time.Until(d)
	return "ok", nil
}
func TestExplicitModelTimeoutLeavesToolDefaultAndParentDeadline(t *testing.T) {
	for _, parentSeconds := range []int{0, 3} {
		p, e := NewPolicy([]string{ToolLLM}, nil, Limits{ModelTimeout: 660 * time.Second})
		if e != nil {
			t.Fatal(e)
		}
		b := &deadlineBroker{}
		s := &Server{Policy: p, Broker: b}
		c := context.Background()
		cancel := func() {}
		if parentSeconds > 0 {
			c, cancel = context.WithTimeout(c, 3*time.Second)
		}
		code, r := s.Do(c, Request{Tool: ToolLLM, Args: map[string]string{"prompt": "test"}})
		cancel()
		want := 660 * time.Second
		if parentSeconds > 0 {
			want = 3 * time.Second
		}
		if code != 200 || !r.OK || b.remaining > want || b.remaining < want-time.Second || p.Limits.CallTimeout != 30*time.Second {
			t.Fatal(code, r, b.remaining, p.Limits)
		}
	}
}
