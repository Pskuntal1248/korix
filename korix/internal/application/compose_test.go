package application

import (
	"strings"
	"testing"
)

const composeApp = `services:
  api:
    build: {context: api}
    expose: [8080]
    depends_on: [db]
  db:
    image: postgres:17
    expose: [5432]
    volumes: [records:/var/lib/postgresql/data]
volumes:
  records: {}
`

func TestPrepareComposeSubset(t *testing.T) {
	c, e := PrepareCompose([]byte(composeApp), policy(), Capabilities{"build.local": true, "storage.run-volume": true})
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Application.Services) != 2 || c.InputDigest == "" || c.Mounts["db"][0].Volume != "records" {
		t.Fatal(c)
	}
}
func TestComposeEscapeAndUnsupportedRefused(t *testing.T) {
	for _, text := range []string{
		"include: [/etc/passwd]\nservices: {}",
		"services: {api: {image: test, privileged: true}}",
		"services: {api: {image: test, network_mode: host}}",
		"services: {api: {image: test, volumes: [/var/run/docker.sock:/sock]}}",
		"services: {api: {image: test, env_file: /etc/passwd}}",
		"services: {api: {image: '${IMAGE}'}}",
		"services: {api: {image: test, x-bypass: yes}}",
		"services: {api: &a {image: test}, db: *a}",
		"services: {api: {build: {context: ../secret}}}",
		"services: {api: {image: test, volumes: [v:/data]}}\nvolumes: {v: {external: true}}",
		"services: {api: {image: test}}\n---\nservices: {}",
		strings.ReplaceAll(composeApp, "records:/var/lib/postgresql/data", "records:/"),
	} {
		if _, e := PrepareCompose([]byte(text), policy(), Capabilities{"build.local": true, "storage.run-volume": true}); e == nil {
			t.Fatalf("accepted %s", text)
		}
	}
}
func TestPerServiceResourceRequest(t *testing.T) {
	input := strings.Replace(composeApp, "image: postgres:17", "image: postgres:17\n    x-korix-resources: {memory_mib: 512, cpu: 2, pids: 256, tmpfs_mib: 128}", 1)
	p, e := PrepareCompose([]byte(input), policy(), Capabilities{"build.local": true, "storage.run-volume": true})
	if e != nil || p.Application.Services[1].Resources.MemoryMiB != 512 {
		t.Fatal(p, e)
	}
}
