package postgresdata

import (
	"github.com/Pskuntal1248/korix/internal/application"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitPostgresAdmissionAndFixture(t *testing.T) {
	root := t.TempDir()
	c := Config{Service: "db", Volume: "records", Mount: "/var/lib/postgresql/data", Fixture: "seed.json", VerificationPolicy: "exact"}
	g := application.ComposePlan{}
	g.Application.Services = []application.Service{{ID: "db", Image: "postgres:16-alpine", Port: 5432, ReadinessType: "tcp", Environment: map[string]string{"POSTGRES_HOST_AUTH_METHOD": "trust", "POSTGRES_USER": "postgres", "POSTGRES_DB": "postgres"}}}
	// Use the real Compose parser so mount semantics remain owned by application.
	raw := `services:
  api:
    image: api:test
    expose: [8080]
    x-korix-readiness: /health
    depends_on: [db]
  db:
    image: postgres:16-alpine
    expose: [5432]
    x-korix-readiness-tcp: true
    environment: {POSTGRES_HOST_AUTH_METHOD: trust, POSTGRES_USER: postgres, POSTGRES_DB: postgres}
    volumes: [records:/var/lib/postgresql/data]
volumes:
  records: {}
`
	os.WriteFile(filepath.Join(root, "compose.yaml"), []byte(raw), 0600)
	p := application.Policy{PerService: application.Resources{MemoryMiB: 1024, CPU: 2, PIDs: 256, TmpfsMiB: 128}, Total: application.Resources{MemoryMiB: 2048, CPU: 4, PIDs: 512, TmpfsMiB: 256}, Defaults: application.Resources{MemoryMiB: 256, CPU: 1, PIDs: 128, TmpfsMiB: 64}}
	var e error
	g, e = application.PrepareCompose([]byte(raw), p, application.Capabilities{"storage.run-volume": true, "config.env": true, "http": true})
	if e != nil {
		t.Fatal(e)
	}
	fixture := `{"api_version":"korix/postgres-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[[1,"seed-v1"]]}]}`
	os.WriteFile(filepath.Join(root, c.Fixture), []byte(fixture), 0600)
	plan, e := Prepare(root, c, g, "api")
	if e != nil || plan.Rows != 1 || len(plan.FixtureSHA256) != 64 {
		t.Fatal(plan, e)
	}
	for _, change := range []func(*Config){func(c *Config) { c.Service = "api" }, func(c *Config) { c.Mount = "/data" }, func(c *Config) { c.Fixture = "../outside" }, func(c *Config) { c.VerificationPolicy = "" }} {
		bad := c
		change(&bad)
		if _, e = Prepare(root, bad, g, "api"); e == nil {
			t.Fatal("bad config accepted", bad)
		}
	}
	for _, replace := range [][2]string{{"postgres:16-alpine", "postgres:17-alpine"}, {"POSTGRES_DB: postgres", "POSTGRES_DB: other"}, {"POSTGRES_HOST_AUTH_METHOD: trust", "POSTGRES_HOST_AUTH_METHOD: scram-sha-256"}, {"POSTGRES_USER: postgres", "POSTGRES_USER: postgres, POSTGRES_PASSWORD: synthetic"}, {"expose: [5432]", "expose: [5433]"}, {"volumes: [records:/var/lib/postgresql/data]", "volumes: [records:/var/lib/postgresql/data:ro]"}} {
		bad, e := application.PrepareCompose([]byte(strings.Replace(raw, replace[0], replace[1], 1)), p, application.Capabilities{"storage.run-volume": true, "config.env": true, "http": true})
		if e == nil {
			e = ValidateConfig(c, bad, "api")
		}
		if e == nil {
			t.Fatal("unsupported DB admitted", replace)
		}
	}
	for _, bad := range []string{strings.Replace(fixture, "korix/postgres-fixture-v1alpha1", "korix/sqlite-fixture-v1alpha1", 1), strings.Replace(fixture, `"tables":`, `"unknown":true,"tables":`, 1), strings.Replace(fixture, `"TEXT"`, `"REAL"`, 1), fixture + " {}"} {
		os.WriteFile(filepath.Join(root, c.Fixture), []byte(bad), 0600)
		if _, e = Prepare(root, c, g, "api"); e == nil {
			t.Fatal("bad fixture accepted")
		}
	}
	os.Remove(filepath.Join(root, c.Fixture))
	os.Symlink("compose.yaml", filepath.Join(root, c.Fixture))
	if _, e = Prepare(root, c, g, "api"); e == nil {
		t.Fatal("symlink fixture accepted")
	}
    }
