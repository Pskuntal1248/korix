package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

func TestResetImagesRefusesPartialAndHelperGraphs(t *testing.T) {
	b := &Backend{}
	if _, err := b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("empty graph accepted")
	}
	primary := &dockerbackend.Backend{}
	b.primary = primary
	b.order = []string{"api"}
	b.services = map[string]*dockerbackend.Backend{"api": primary}
	b.Images = []dockercli.ImageIdentity{{Role: "helper"}}
	if _, err := b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("incomplete helper readback accepted")
	}
	b.Images = nil
	b.helperImageID = "unverified"
	if _, err := b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("helper identity ignored")
	}
	b.helperImageID = ""
	if _, err := b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("unstarted service accepted")
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.ReadResetImages(c); err == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestResetImagesReadsEveryServiceAndRejectsDrift(t *testing.T) {
	hash := "sha256:" + strings.Repeat("a", 64)
	drift := false
	exec := func(_ context.Context, args ...string) (string, error) {
		if args[0] == "port" {
			return "127.0.0.1:12345", nil
		}
		if args[0] == "container" && args[3] == dockercli.InvariantFormat {
			return `{"image":"` + hash + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
		}
		if args[0] == "container" || args[0] == "image" {
			if drift && strings.HasSuffix(args[len(args)-1], "-db") {
				return "sha256:" + strings.Repeat("b", 64), nil
			}
			return hash, nil
		}
		return "", nil
	}
	children := map[string]*dockerbackend.Backend{}
	for _, id := range []string{"api", "db"} {
		child := &dockerbackend.Backend{RunID: "reset-test-1234", ServiceID: id, Exec: exec}
		if err := child.Setup(context.Background(), &scenario.Scenario{App: scenario.App{Image: "app:test", Port: 8080}}); err != nil {
			t.Fatal(err)
		}
		children[id] = child
	}
	b := &Backend{primary: children["api"], services: children, order: []string{"db", "api"}}
	got, err := b.ReadResetImages(context.Background())
	if err != nil || len(got) != 2 || got["service-api"] != hash || got["service-db"] != hash {
		t.Fatal(got, err)
	}
	drift = true
	if _, err = b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("secondary image drift accepted")
	}
}

func TestResetImagesFullGraphSetupReadsLiveObserver(t *testing.T) {
	root, s := fixture(t, model)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	hash := "sha256:" + strings.Repeat("a", 64)
	drift := false
	b := NewOS("reset-test-1234", root, pol())
	b.Exec = func(_ context.Context, args ...string) (string, error) {
		if args[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if args[0] == "container" && args[3] == dockercli.InvariantFormat {
			return `{"image":"` + hash + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
		}
		if args[0] == "container" || args[0] == "image" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if drift && strings.Contains(args[len(args)-1], "korix-relay-") {
				return "sha256:" + strings.Repeat("b", 64), nil
			}
			return hash, nil
		}
		return "", nil
	}
	// Force the complete immutable map through graph and child setup.
	b.ExpectedResetImages = map[string]string{"helper": hash, "service-api": hash, "service-db": hash}
	if err := b.Setup(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	got, err := b.ReadResetImages(context.Background())
	if err != nil || len(got) != 3 || got["helper"] != hash {
		t.Fatal(got, err)
	}
	drift = true
	if _, err = b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("live observer drift accepted")
	}
}

func TestPinnedGraphImagesRequireCompleteMapBeforeResources(t *testing.T) {
	root, s := fixture(t, model)
	for _, expected := range []map[string]string{{}, {"helper": "sha256:" + strings.Repeat("a", 64)}, {"helper": "tag:latest", "service-api": "missing", "service-db": "missing"}} {
		b := NewOS("reset-test-1234", root, pol())
		b.ExpectedResetImages = expected
		effects := 0
		b.Exec = func(_ context.Context, args ...string) (string, error) {
			if args[0] != "image" {
				effects++
			}
			return "sha256:" + strings.Repeat("a", 64), nil
		}
		if err := b.Setup(context.Background(), s); err == nil || effects != 0 {
			t.Fatal("incomplete reset contract had effects", err, effects)
		}
	}
}

func TestGraphPreparesOriginallyAutopulledHelperBeforeLaunch(t *testing.T) {
	root, s := fixture(t, model)
	hash := "sha256:" + strings.Repeat("a", 64)
	pulled := false
	started := false
	b := NewOS("reset-test-1234", root, pol())
	b.Exec = func(_ context.Context, args ...string) (string, error) {
		if args[0] == "image" && args[1] == "inspect" && args[len(args)-1] == fixedHelperReference && !pulled {
			return "", errors.New("not local")
		}
		if args[0] == "image" && args[1] == "ls" {
			return "", nil
		}
		if args[0] == "pull" {
			if args[1] != fixedHelperReference {
				t.Fatal(args)
			}
			pulled = true
			return "", nil
		}
		if args[0] == "image" {
			return hash, nil
		}
		if args[0] == "run" {
			started = true
			line := strings.Join(args, " ")
			if !pulled || strings.Contains(line, fixedHelperReference) || !strings.Contains(line, hash) {
				t.Fatal("unprepared helper launched", line)
			}
			return "", errors.New("stop after first pinned launch")
		}
		return "", nil
	}
	if err := b.Setup(context.Background(), s); err == nil || !pulled || !started {
		t.Fatal(err, pulled, started)
	}
}
