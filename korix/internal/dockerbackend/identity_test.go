package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"strings"
	"testing"
)

func TestRecreatePinsObservedImageNotMutableTag(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	s := scn("mutable:latest")
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	id := "sha256:" + strings.Repeat("a", 64)
	if b.base.Image != id || b.cur.Image != id {
		t.Fatal("not pinned", b.base.Image, b.cur.Image)
	}
	images := b.RuntimeImages()
	if len(images) != 1 || images[0].Requested != "mutable:latest" || images[0].LocalID != id {
		t.Fatal(images)
	}
	images[0].LocalID = "caller-mutation"
	if b.RuntimeImages()[0].LocalID != id {
		t.Fatal("alias")
	}
	f.calls = nil
	if _, e := b.SetEnv(context.Background(), "MODE", "ok"); e != nil {
		t.Fatal(e)
	}
	if e := b.Reset(context.Background()); e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, "run ") {
			count++
			if !strings.Contains(c, id) || strings.Contains(c, "mutable:latest") {
				t.Fatal(c)
			}
		}
	}
	if count != 2 {
		t.Fatal(count)
	}
}
func TestIdentityFailureFailsSetupNotFalseSuccess(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	orig := b.Exec
	b.Exec = func(c context.Context, a ...string) (string, error) {
		if a[0] == "container" {
			return "", errors.New("identity failed")
		}
		return orig(c, a...)
	}
	if e := b.Setup(context.Background(), scn("mutable:latest")); e == nil {
		t.Fatal("setup succeeded without actual image identity")
	}
	if len(b.RuntimeImages()) != 0 {
		t.Fatal("invented identity")
	}
}
func TestAgentBuildPinsImageID(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	s := scn("mutable:latest")
	s.Agent = &scenario.Agent{Build: &scenario.AgentBuild{Context: "agent"}}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	id := "sha256:" + strings.Repeat("a", 64)
	if b.AgentImage() != id || len(b.RuntimeImages()) != 2 || b.RuntimeImages()[0].Role != "agent" {
		t.Fatal(b.AgentImage(), b.RuntimeImages())
	}
}
