package failure

import (
	"errors"
	"fmt"
	"testing"
)

func TestClassOf(t *testing.T) {
	e := fmt.Errorf("wrapped: %w", New(Agent, "agent_timeout", errors.New("x")))
	if ClassOf(e) != Agent {
		t.Fatal("class lost through wrapping")
	}
	if ClassOf(errors.New("plain")) != Unknown {
		t.Fatal("plain error must be unknown")
	}
	if Environment.Counts() || !Agent.Counts() || !App.Counts() {
		t.Fatal("only environment failures are excluded from scores")
	}
}
