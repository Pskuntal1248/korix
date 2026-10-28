package application

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExplicitStartupEnvironmentCopiedAndFingerprintBound(t *testing.T) {
	input := []Service{{ID: "api", Image: "test", State: "ephemeral", Environment: map[string]string{"DB_HOST": "db", "MODE": "safe-value"}}}
	a, e := Compile(input, policy(), Capabilities{})
	if e != nil {
		t.Fatal(e)
	}
	input[0].Environment["MODE"] = "different-value"
	if a.Services[0].Environment["MODE"] != "safe-value" {
		t.Fatal("caller mutated compiled config")
	}
	b, e := Compile(input, policy(), Capabilities{})
	if e != nil || a.Fingerprint == b.Fingerprint {
		t.Fatal("config identity unchanged", e)
	}
	raw, _ := json.Marshal(a)
	if strings.Contains(string(raw), "safe-value") || strings.Contains(string(raw), "different-value") || !strings.Contains(string(raw), `"environment_keys":["DB_HOST","MODE"]`) {
		t.Fatal(string(raw))
	}
}
func TestInitialEnvironmentRefusesUnsupportedValues(t *testing.T) {
	for _, env := range []map[string]string{{"TOKEN": "x"}, {"KORIX_TASK": "x"}, {"BAD=KEY": "x"}, {"DB_URL": "scheme://u:p@host"}, {"MODE": "$FROM_HOST"}, {"MODE": "line\nbreak"}, {"MODE": strings.Repeat("x", 4097)}} {
		if e := ValidateEnvironment(env); e == nil {
			t.Fatal(env)
		}
	}
	if e := ValidateEnvironment(map[string]string{"DB_HOST": "db", "HTTP_URL": "http://db:8080", "EMPTY": ""}); e != nil {
		t.Fatal(e)
	}
}
func TestComposeInitialEnvironmentLiteralStringOnly(t *testing.T) {
	good := `services: {api: {image: test, environment: {MODE: "safe", DB_HOST: "db"}}}`
	a, e := PrepareCompose([]byte(good), policy(), Capabilities{})
	if e != nil || a.Application.Services[0].Environment["DB_HOST"] != "db" {
		t.Fatal(a, e)
	}
	for _, bad := range []string{`{MODE: 1}`, `{MODE: true}`, `{MODE: null}`, `[MODE=host]`, `{MODE: "$HOST"}`, `{TOKEN: "private"}`} {
		input := `services: {api: {image: test, environment: ` + bad + `}}`
		if _, e := PrepareCompose([]byte(input), policy(), Capabilities{}); e == nil {
			t.Fatal(bad)
		}
	}
}
