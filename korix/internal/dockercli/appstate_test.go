package dockercli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

const (
	appStateRun  = "unit-test-run-0001"
	appStateName = "korix-app-unit-test-run-0001"
)

var (
	appStateImage = "sha256:" + strings.Repeat("b0", 32)
	appStateID    = strings.Repeat("a1", 32)
)

func appStateJSON(running bool, status string, code string) string {
	return fmt.Sprintf(`{"id":%q,"image":%q,"labels":{"korix.managed":"true","korix.role":"app","korix.run":%q},"running":%t,"status":%q,"exit_code":%s}`, appStateID, appStateImage, appStateRun, running, status, code)
}

func inspectWith(out string) (AppState, error, []string) {
	var got []string
	read := func(_ context.Context, args ...string) (string, error) {
		got = args
		return out, nil
	}
	st, err := InspectRunApp(context.Background(), read, appStateName, appStateRun, appStateImage)
	return st, err, got
}

func TestInspectRunAppUsesOneFixedBoundedProjection(t *testing.T) {
	st, err, args := inspectWith(appStateJSON(false, "exited", "137") + "\n")
	if err != nil || !st.KnownStopped() || st.ExitCode != 137 || st.Status != "exited" || st.ID != appStateID {
		t.Fatal(st, err)
	}
	want := []string{"container", "inspect", "--format", AppStateFormat, appStateName}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Fatal(args)
	}
	for _, forbidden := range []string{".Config.Env", ".Config.Cmd", ".Config.Entrypoint", ".Mounts", ".HostConfig", ".Config}}", "inspect}}", ".Config.Labels}}"} {
		if strings.Contains(AppStateFormat, forbidden) {
			t.Fatalf("projection reads %s", forbidden)
		}
	}
}

func TestInspectRunAppOnlyExitedOrDeadIsKnownStopped(t *testing.T) {
	cases := []struct {
		running bool
		status  string
		stopped bool
	}{
		{false, "exited", true}, {false, "dead", true},
		{false, "created", false}, {false, "removing", false},
		{true, "running", false}, {true, "paused", false}, {true, "restarting", false},
	}
	for _, c := range cases {
		st, err, _ := inspectWith(appStateJSON(c.running, c.status, "0"))
		if err != nil || st.KnownStopped() != c.stopped {
			t.Fatalf("%+v: %+v %v", c, st, err)
		}
	}
	for _, c := range []struct {
		running bool
		status  string
	}{{true, "exited"}, {true, "dead"}, {true, "created"}, {true, "removing"}, {false, "running"}, {false, "paused"}, {false, "restarting"}, {false, "unknown"}, {false, ""}, {false, "EXITED"}, {true, "Running"}} {
		if st, err, _ := inspectWith(appStateJSON(c.running, c.status, "0")); err == nil || st.KnownStopped() {
			t.Fatalf("incoherent or unknown state accepted: %+v %+v", c, st)
		}
	}
}

func TestInspectRunAppRejectsIdentityMismatchAndBadFields(t *testing.T) {
	good := appStateJSON(false, "exited", "137")
	rep := func(old, new string) string {
		if !strings.Contains(good, old) {
			t.Fatal("fixture drift", old)
		}
		return strings.Replace(good, old, new, 1)
	}
	bad := map[string]string{
		"wrong run":            rep(`"korix.run":"`+appStateRun+`"`, `"korix.run":"other-run-0000002"`),
		"wrong image":          rep(appStateImage, "sha256:"+strings.Repeat("c", 64)),
		"tag not id":           rep(appStateImage, "busybox:1.36"),
		"not managed":          rep(`"korix.managed":"true"`, `"korix.managed":"false"`),
		"managed null":         rep(`"korix.managed":"true"`, `"korix.managed":null`),
		"wrong role":           rep(`"korix.role":"app"`, `"korix.role":"agent"`),
		"role missing":         rep(`"korix.role":"app",`, ``),
		"run missing":          rep(`,"korix.run":"`+appStateRun+`"`, ``),
		"short id":             rep(appStateID, appStateID[:63]),
		"uppercase id":         rep(appStateID, strings.ToUpper(appStateID)),
		"non-hex id":           rep(appStateID, strings.Repeat("g", 64)),
		"id missing":           rep(`"id":"`+appStateID+`",`, ``),
		"id null":              rep(`"id":"`+appStateID+`"`, `"id":null`),
		"image null":           rep(`"image":"`+appStateImage+`"`, `"image":null`),
		"running missing":      rep(`"running":false,`, ``),
		"running null":         rep(`"running":false`, `"running":null`),
		"running string":       rep(`"running":false`, `"running":"false"`),
		"status missing":       rep(`"status":"exited",`, ``),
		"status null":          rep(`"status":"exited"`, `"status":null`),
		"exit missing":         rep(`,"exit_code":137`, ``),
		"exit null":            rep(`"exit_code":137`, `"exit_code":null`),
		"exit string":          rep(`"exit_code":137`, `"exit_code":"137"`),
		"exit negative":        rep(`"exit_code":137`, `"exit_code":-1`),
		"exit too large":       rep(`"exit_code":137`, `"exit_code":256`),
		"exit float":           rep(`"exit_code":137`, `"exit_code":137.0`),
		"exit exponent":        rep(`"exit_code":137`, `"exit_code":1.37e2`),
		"exit leading zero":    rep(`"exit_code":137`, `"exit_code":0137`),
		"duplicate running":    rep(`"running":false`, `"running":false,"running":true`),
		"duplicate status":     rep(`"status":"exited"`, `"status":"exited","status":"running"`),
		"duplicate label":      rep(`"korix.run":"`+appStateRun+`"`, `"korix.run":"`+appStateRun+`","korix.run":"x"`),
		"case alias running":   rep(`"running":false`, `"running":false,"Running":true`),
		"case alias status":    rep(`"status":"exited"`, `"Status":"exited"`),
		"case alias exit":      rep(`"exit_code":137`, `"Exit_Code":137`),
		"case alias label":     rep(`"korix.run":"`+appStateRun+`"`, `"KORIX.RUN":"`+appStateRun+`"`),
		"extra member":         rep(`"running":false`, `"running":false,"env":["A=b"]`),
		"extra label":          rep(`"korix.role":"app"`, `"korix.role":"app","other":"x"`),
		"labels null":          rep(`"labels":{"korix.managed":"true","korix.role":"app","korix.run":"`+appStateRun+`"}`, `"labels":null`),
		"labels array":         rep(`"labels":{"korix.managed":"true","korix.role":"app","korix.run":"`+appStateRun+`"}`, `"labels":[]`),
		"trailing json":        good + `{}`,
		"trailing garbage":     good + `x`,
		"two documents":        good + "\n" + good,
		"array wrapper":        "[" + good + "]",
		"empty":                "",
		"null":                 "null",
		"not json":             "No such container",
		"truncated":            good[:len(good)-1],
		"oversized":            good + strings.Repeat(" ", 8192),
		"oversized json field": rep(`"status":"exited"`, `"status":"`+strings.Repeat("x", 9000)+`"`),
	}
	for name, out := range bad {
		if st, err, _ := inspectWith(out); err == nil || st.KnownStopped() {
			t.Errorf("%s accepted: %+v", name, st)
		}
	}
	if _, err, _ := inspectWith(good); err != nil {
		t.Fatal("control fixture rejected", err)
	}
}

func TestInspectRunAppRefusesWithoutExactExpectations(t *testing.T) {
	ok := func(context.Context, ...string) (string, error) { return appStateJSON(false, "exited", "1"), nil }
	fail := func(context.Context, ...string) (string, error) { return "", errors.New("daemon down") }
	for name, fn := range map[string]func() error{
		"no reader": func() error {
			_, e := InspectRunApp(context.Background(), nil, appStateName, appStateRun, appStateImage)
			return e
		},
		"no name": func() error {
			_, e := InspectRunApp(context.Background(), ok, "", appStateRun, appStateImage)
			return e
		},
		"bad run": func() error {
			_, e := InspectRunApp(context.Background(), ok, appStateName, "", appStateImage)
			return e
		},
		"no image": func() error { _, e := InspectRunApp(context.Background(), ok, appStateName, appStateRun, ""); return e },
		"tag image": func() error {
			_, e := InspectRunApp(context.Background(), ok, appStateName, appStateRun, "busybox:1.36")
			return e
		},
		"inspect error": func() error {
			_, e := InspectRunApp(context.Background(), fail, appStateName, appStateRun, appStateImage)
			return e
		},
	} {
		if fn() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
