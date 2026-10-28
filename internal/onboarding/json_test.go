package onboarding

import (
	"bytes"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"reflect"
	"testing"
)

func TestStructuredJSONUsesExactlyTheTypedProfile(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/json-incident-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	p := Profile{APIVersion: Version, Name: s.Metadata.Name, Compose: s.App.Compose.File, Primary: s.App.Compose.Service, Incident: *s.Incident, Agent: s.Agent, Checks: s.Checks, Preserve: s.Preserve, Config: s.App.Config, Data: s.App.Data, Restart: s.RestartProbe, Limits: s.Limits}
	raw, e := yaml.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var fields any
	if e = yaml.Unmarshal(raw, &fields); e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(fields)
	if e != nil {
		t.Fatal(e)
	}
	out, e := ParseJSON(b)
	if e != nil || !reflect.DeepEqual(p, out) {
		t.Fatal("structured JSON lost typed profile", e)
	}
	round, _ := yaml.Marshal(out)
	if !bytes.Equal(raw, round) {
		t.Fatal("not canonical roundtrip")
	}
	for _, b := range []string{`{"name":"a","name":"b"}`, `{"agent":{"tools":[],"tools":[]}}`, `{"limits":{"setup":10}}`, `{"unknown":"x"}`, `null`, `[]`, `{} {}`, `{"single":{"health":{"tcp":true,"unexpected":1}}}`} {
		if _, e = ParseJSON([]byte(b)); e == nil {
			t.Fatal("accepted ambiguous/unknown input", b)
		}
	}
	schema := ProfileSchema()
	rawSchema, _ := json.Marshal(schema)
	if !bytes.Contains(rawSchema, []byte(`"serviceConfigKeys"`)) || !bytes.Contains(rawSchema, []byte(`"setup":{"description":"Go duration, e.g.30s or3m","type":"string"}`)) {
		t.Fatal(string(rawSchema))
	}
}
