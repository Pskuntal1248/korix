package agenthost_test

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"testing"
	"time"
)

type failedStop struct{ server *gateway.Server }

func (f failedStop) Start(ctx context.Context, _ agenthost.Launch) error {
	_, r := f.server.Do(ctx, gateway.Request{Tool: gateway.ToolSubmit})
	if !r.OK {
		return errors.New("submit failed")
	}
	return nil
}
func (f failedStop) Wait(context.Context) error { return nil }
func (f failedStop) Stop(context.Context) error { return errors.New("cleanup unconfirmed") }
func TestHTTPHostCleanupFailureCannotBecomeScoredSuccess(t *testing.T) {
	policy, e := gateway.NewPolicy([]string{"submit"}, nil, gateway.Limits{})
	if e != nil {
		t.Fatal(e)
	}
	server := &gateway.Server{Policy: policy}
	host := &agenthost.Host{Server: server, Transport: loopback{}, Launcher: failedStop{server}, StopTimeout: time.Second}
	if err := host.Run(context.Background()); failure.ClassOf(err) != failure.Environment {
		t.Fatal("cleanup failure became success", err)
	}
}
func TestHTTPHostIncompleteRefusesWithoutPanic(t *testing.T) {
	if err := (&agenthost.Host{}).Run(context.Background()); failure.ClassOf(err) != failure.Environment {
		t.Fatal(err)
	}
}
