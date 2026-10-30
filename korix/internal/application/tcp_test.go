package application

import (
	"strings"
	"testing"
)

func TestExplicitTCPDependencyReadiness(t *testing.T) {
	text := `services: {db: {image: redis:7, expose: [6379], x-korix-readiness-tcp: true}}`
	p, e := PrepareCompose([]byte(text), policy(), Capabilities{})
	if e != nil || p.Application.Services[0].ReadinessType != "tcp" {
		t.Fatal(p, e)
	}
	for _, bad := range []string{strings.Replace(text, "expose: [6379], ", "", 1), strings.Replace(text, "x-korix-readiness-tcp: true", "x-korix-readiness-tcp: true, x-korix-readiness: /health", 1)} {
		if _, e = PrepareCompose([]byte(bad), policy(), Capabilities{}); e == nil {
			t.Fatal(bad)
		}
	}
}
