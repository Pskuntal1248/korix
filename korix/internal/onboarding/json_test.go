package onboarding

import (
	"bytes"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"reflect"
	"testing"
	"time"
)

func TestStructuredJSONUsesExactlyTheTypedProfile(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/json-incident-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	p := Profile{Diagnosis: &diagnosis.Expected{Component: "db", Cause: "json-config-value-invalid"}, APIVersion: Version, Name: s.Metadata.Name, Compose: s.App.Compose.File, Primary: s.App.Compose.Service, Incident: *s.Incident, Agent: s.Agent, Checks: s.Checks, Preserve: s.Preserve, Config: s.App.Config, Data: s.App.Data, Restart: s.RestartProbe, Limits: s.Limits}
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
	if !bytes.Contains(rawSchema, []byte(`"diagnosis"`)) || !bytes.Contains(rawSchema, []byte(`"setup":{"description":"Go duration, e.g.30s or3m","type":"string"}`)) {
		t.Fatal(string(rawSchema))
	}
}

func TestDiagnosisJSONFieldsCompileAndRemainControllerOnly(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/diagnosis-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	p := Profile{APIVersion: Version, Name: s.Metadata.Name, Compose: s.App.Compose.File, Primary: s.App.Compose.Service, Incident: *s.Incident, Agent: s.Agent, Checks: s.Checks, Preserve: s.Preserve, Config: s.App.Config, Data: s.App.Data, Restart: s.RestartProbe, Limits: s.Limits, Diagnosis: s.Diagnosis}
	raw, _ := yaml.Marshal(p)
	var fields any
	yaml.Unmarshal(raw, &fields)
	b, _ := json.Marshal(fields)
	parsed, e := ParseJSON(b)
	if e != nil {
		t.Fatal(e)
	}
	compiled, e := Compile(parsed, "../..", "../../test/multiservice/runtime-policy.json")
	if e != nil {
		t.Fatal(e)
	}
	if compiled.Scenario.Diagnosis == nil || compiled.Scenario.Diagnosis.Cause != "json-config-value-invalid" {
		t.Fatal("diagnosis lost")
	}
	changed := bytes.Replace(b, []byte(`"cause":"json-config-value-invalid"`), []byte(`"cause":"invalid space"`), 1)
	bad, e := ParseJSON(changed)
	if e == nil {
		_, e = Compile(bad, "../..", "../../test/multiservice/runtime-policy.json")
	}
	if e == nil {
		t.Fatal("invalid labels accepted")
	}
}

func TestStabilityJSONRetainsBoundedIndependentWindow(t *testing.T) {
	p, root, policy := owned(t)
	p.Stability = &scenario.Stability{Samples: 2, Interval: scenario.Duration{Duration: time.Second}}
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
	parsed, e := ParseJSON(b)
	if e != nil {
		t.Fatal(e)
	}
	c, e := Compile(parsed, root, policy)
	if e != nil || c.Scenario.Stability == nil || c.Scenario.Stability.Samples != 2 || c.Scenario.Stability.Interval.Duration != time.Second {
		t.Fatal(c, e)
	}
}
