package runrecovery

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dockercli"
)

var own = Owner{Version, "run-recovery-12345678"}

type daemon struct {
	resources                                 map[string]Resource
	calls                                     []string
	mismatch, attached, noRemove, unavailable bool
}

func fixture() *daemon {
	return &daemon{resources: map[string]Resource{
		strings.Repeat("a", 64):        {"container", strings.Repeat("a", 64), "korix-app-" + own.RunID + "-api", "app"},
		strings.Repeat("b", 64):        {"network", strings.Repeat("b", 64), "korix-net-" + own.RunID, "network"},
		"korix-" + own.RunID + "-data": {"volume", "korix-" + own.RunID + "-data", "korix-" + own.RunID + "-data", "volume"},
	}}
}
func (d *daemon) exec(_ context.Context, a ...string) (string, error) {
	line := strings.Join(a, " ")
	d.calls = append(d.calls, line)
	if d.unavailable {
		return "", errors.New("daemon unavailable")
	}
	if strings.Contains(line, "--filter volume=") {
		if d.attached {
			return strings.Repeat("e", 64), nil
		}
		return "", nil
	}
	if a[0] == "ps" || (len(a) > 1 && a[1] == "ls") {
		if !strings.Contains(line, "label=korix.run="+own.RunID) || !strings.Contains(line, "label=korix.managed=true") {
			return "", errors.New("unscoped list")
		}
		kind := a[0]
		if kind == "ps" {
			kind = "container"
		}
		ids := []string{}
		for id, r := range d.resources {
			if r.Kind == kind {
				ids = append(ids, id)
			}
		}
		return strings.Join(ids, "\n"), nil
	}
	if len(a) > 1 && a[1] == "inspect" {
		r, ok := d.resources[a[len(a)-1]]
		if !ok {
			return "", errors.New("gone")
		}
		labels := dockercli.Labels(own.RunID, r.Role)
		if d.mismatch {
			labels[dockercli.LabelRun] = "other-run"
		}
		b, _ := json.Marshal(map[string]any{"ID": r.ID, "Name": r.Name, "Labels": labels})
		return string(b), nil
	}
	if a[0] == "rm" || (len(a) > 1 && a[1] == "rm") {
		if !d.noRemove {
			delete(d.resources, a[len(a)-1])
		}
		return "", nil
	}
	return "", errors.New("unexpected command: " + line)
}
func TestRecoveryRetainsDataAndNeverChangesImages(t *testing.T) {
	d := fixture()
	p, e := Discover(context.Background(), d.exec, own, false)
	if e != nil || len(p.Resources) != 3 {
		t.Fatal(p, e)
	}
	events := []Event{}
	sink := func(e Event) error { events = append(events, e); return nil }
	final, e := Apply(context.Background(), d.exec, own, false, p.SHA256, sink)
	if e != nil || len(final.Resources) != 1 || final.Resources[0].Kind != "volume" {
		t.Fatal(final, e)
	}
	if events[0].Stage != "start" || events[len(events)-1].Status != "runtime_absent_data_retained" {
		t.Fatal(events)
	}
	for _, c := range d.calls {
		if strings.HasPrefix(c, "image") || strings.Contains(c, "prune") || strings.HasPrefix(c, "volume rm") {
			t.Fatal(c)
		}
	}
	// Explicit data flag changes the digest. A prior non-destructive plan cannot approve it.
	if _, e = Apply(context.Background(), d.exec, own, true, p.SHA256, sink); e == nil {
		t.Fatal("old plan applied")
	}
	p, e = Discover(context.Background(), d.exec, own, true)
	if e != nil {
		t.Fatal(e)
	}
	final, e = Apply(context.Background(), d.exec, own, true, p.SHA256, sink)
	if e != nil || len(final.Resources) != 0 || events[len(events)-1].Status != "selected_resources_absent" {
		t.Fatal(final, e)
	}
}
func TestRecoveryRefusalsAndUncertainEvidence(t *testing.T) {
	for _, mode := range []string{"scope", "daemon", "wrong-digest", "changed-inventory", "sink-before", "sink-after", "leftovers", "attached"} {
		t.Run(mode, func(t *testing.T) {
			d := fixture()
			p, e := Discover(context.Background(), d.exec, own, true)
			if e != nil {
				t.Fatal(e)
			}
			confirm := p.SHA256
			switch mode {
			case "scope":
				d.mismatch = true
			case "daemon":
				d.unavailable = true
			case "wrong-digest":
				confirm = "bad"
			case "changed-inventory":
				delete(d.resources, strings.Repeat("a", 64))
			case "leftovers":
				d.noRemove = true
			case "attached":
				d.attached = true
			}
			events := 0
			_, e = Apply(context.Background(), d.exec, own, true, confirm, func(ev Event) error {
				events++
				if mode == "sink-before" || mode == "sink-after" && ev.Stage == "remove_returned" {
					return errors.New("disk failed")
				}
				return nil
			})
			if e == nil {
				t.Fatal("unsafe recovery passed")
			}
			removed := 0
			for _, c := range d.calls {
				if strings.HasPrefix(c, "rm ") || strings.Contains(c, " rm ") {
					removed++
				}
			}
			if mode == "scope" || mode == "daemon" || mode == "wrong-digest" || mode == "changed-inventory" || mode == "sink-before" {
				if removed != 0 {
					t.Fatal("effects despite missing authority/evidence")
				}
			}
			if mode == "sink-after" && removed != 1 {
				t.Fatal("continued after uncertain receipt", removed, events)
			}
		})
	}
}
func TestRecoveryRechecksOwnershipAfterDurableStart(t *testing.T) {
	d := fixture()
	p, _ := Discover(context.Background(), d.exec, own, false)
	_, e := Apply(context.Background(), d.exec, own, false, p.SHA256, func(ev Event) error {
		if ev.Stage == "start" {
			d.mismatch = true
		}
		return nil
	})
	if e == nil {
		t.Fatal("ownership race ignored")
	}
	for _, c := range d.calls {
		if strings.HasPrefix(c, "rm ") {
			t.Fatal(c)
		}
	}
}
func TestInvalidOwnerDoesNotReadDaemon(t *testing.T) {
	d := fixture()
	for _, o := range []Owner{{Version, ""}, {"wrong", own.RunID}} {
		if _, e := Discover(context.Background(), d.exec, o, false); e == nil {
			t.Fatal(o)
		}
	}
	if len(d.calls) != 0 {
		t.Fatal(d.calls)
	}
}
