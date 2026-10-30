package dockerbackend

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/Pskuntal1248/korix/internal/application"
)

// DeclaredEnvironment reads only explicitly declared non-secret keys. Image-
// inherited/host variables and values never enter this observation or verdict.
func (b *Backend) DeclaredEnvironment(ctx context.Context, want map[string]string) (bool, error) {
	if len(want) == 0 {
		return true, nil
	}
	if application.ValidateEnvironment(want) != nil {
		return false, errors.New("declared environment invalid")
	}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var terms []string
	for _, k := range keys {
		raw, _ := json.Marshal(k)
		terms = append(terms, "(eq (index (split . \"=\") 0) "+string(raw)+")")
	}
	format := `{{range .Config.Env}}{{if or ` + strings.Join(terms, " ") + `}}{{json .}}{{println}}{{end}}{{end}}`
	out, e := b.Exec(ctx, "container", "inspect", "--format", format, b.name)
	if e != nil || len(out) > 64<<10 {
		return false, errors.New("declared environment unavailable")
	}
	seen := map[string]bool{}
	matches := true
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		var entry string
		if json.Unmarshal([]byte(line), &entry) != nil {
			return false, errors.New("declared environment malformed")
		}
		k, v, ok := strings.Cut(entry, "=")
		expected, allowed := want[k]
		if !ok || !allowed {
			return false, errors.New("unexpected environment observation")
		}
		if seen[k] || v != expected {
			matches = false
		}
		seen[k] = true
	}
	return matches && len(seen) == len(want), nil
}
