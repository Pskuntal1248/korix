package application

import (
	"math"
	"testing"
)

func policy() Policy {
	return Policy{Resources{4096, 4, 1024, 512}, Resources{8192, 8, 2048, 1024}, Resources{256, 1, 128, 64}, true, nil}
}
func services() []Service {
	return []Service{{ID: "api", Image: "api:test", DependsOn: []string{"db"}, State: "ephemeral"}, {ID: "db", Image: "db:test", State: "run-volume"}}
}
func TestGraphCompile(t *testing.T) {
	s := services()
	a, e := Compile(s, policy(), Capabilities{"storage.run-volume": true})
	if e != nil {
		t.Fatal(e)
	}
	if a.Fingerprint == "" || a.Services[0].Resources.MemoryMiB != 256 {
		t.Fatal(a)
	}
	s[0].DependsOn[0] = "bad"
	if a.Services[0].DependsOn[0] != "db" {
		t.Fatal("input aliases prepared")
	}
	b, e := Compile(services(), policy(), Capabilities{"storage.run-volume": true})
	if e != nil || a.Fingerprint != b.Fingerprint {
		t.Fatal("unstable fingerprint", e)
	}
}
func TestGraphRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func([]Service, *Policy)
	}{
		{"duplicate", func(s []Service, p *Policy) { s[1].ID = "api" }},
		{"cycle", func(s []Service, p *Policy) { s[1].DependsOn = []string{"api"} }},
		{"missing", func(s []Service, p *Policy) { s[0].DependsOn = []string{"x"} }},
		{"privilege", func(s []Service, p *Policy) { s[0].Required = []string{"host.shell"} }},
		{"excess", func(s []Service, p *Policy) { s[0].Resources = Resources{5000, 1, 128, 64} }},
		{"NaN", func(s []Service, p *Policy) { s[0].Resources = Resources{256, math.NaN(), 128, 64} }},
		{"total", func(s []Service, p *Policy) { p.Total = p.Defaults }},
		{"build-trust", func(s []Service, p *Policy) {
			s[0].Image = ""
			s[0].Build = &Build{".", "Dockerfile"}
			p.TrustedLocalBuild = false
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := services()
			p := policy()
			tc.edit(s, &p)
			if _, e := Compile(s, p, Capabilities{"storage.run-volume": true, "build.local": true}); e == nil {
				t.Fatal("accepted")
			}
		})
	}
}
func TestNoImplicitVolumeSupport(t *testing.T) {
	if _, e := Compile(services(), policy(), nil); e == nil {
		t.Fatal("volume capability ignored")
	}
}
