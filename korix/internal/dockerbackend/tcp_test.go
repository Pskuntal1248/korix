package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/checks"
	"net"
	"testing"
	"time"
)

func TestTCPReadinessActualListenerAndClosedPort(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	b := &Backend{env: &checks.Env{BaseURL: "http://" + ln.Addr().String()}, Poll: time.Millisecond}
	s := scn("image")
	s.App.Health.TCP = true
	s.App.Health.Within.Duration = 5 * time.Millisecond
	if e = b.WaitHealthy(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	ln.Close()
	if e = b.WaitHealthy(context.Background(), s); !errors.Is(e, errTCPUnavailable) {
		t.Fatal(e)
	}
	if e = b.WaitFaultSettled(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	for _, url := range []string{"http://outside.invalid:123", "http://127.0.0.1:123/path", "https://127.0.0.1:123"} {
		b.env.BaseURL = url
		if e = b.WaitHealthy(context.Background(), s); e == nil {
			t.Fatal(url)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e = b.WaitHealthy(ctx, s); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestTCPObserverTransportFailureNotReadinessFailure(t *testing.T) {
	b := &Backend{env: &checks.Env{}, TCPProbe: func(context.Context) error { return errors.New("observer absent") }}
	s := scn("x")
	s.App.Health.TCP = true
	if e := b.WaitFaultSettled(context.Background(), s); e == nil || errors.Is(e, errTCPUnavailable) {
		t.Fatal(e)
	}
}
