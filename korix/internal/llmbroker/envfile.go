package llmbroker

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
)

// ReadKeyFile reads only name from a literal env file. It never executes or
// expands content and never exports values to child processes. Shell syntax,
// substitutions, multiline values and duplicate target keys are rejected.
// Unrelated entries are ignored. Error messages never contain file contents.
func ReadKeyFile(path, name string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("llmbroker: cannot open environment file")
	}
	defer f.Close()
	return readKey(f, name)
}

func readKey(r io.Reader, name string) (string, error) {
	s := bufio.NewScanner(io.LimitReader(r, 1<<20+1))
	s.Buffer(make([]byte, 4096), 64<<10)
	var value string
	found := false
	size := 0
	for s.Scan() {
		size += len(s.Bytes()) + 1
		if size > 1<<20 {
			return "", errors.New("llmbroker: environment file is too large")
		}
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, v, ok := strings.Cut(line, "=")
		if strings.TrimSpace(key) != name {
			continue
		}
		if !ok || found {
			return "", errors.New("llmbroker: missing assignment or duplicate key in environment file")
		}
		found = true
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '\'' || v[0] == '"') {
			q := v[0]
			if v[len(v)-1] != q {
				return "", errors.New("llmbroker: invalid quoted key in environment file")
			}
			v = v[1 : len(v)-1]
		}
		if v == "" || strings.ContainsAny(v, "$`\\\"' \t\r\n\x00") {
			return "", errors.New("llmbroker: key must be a nonempty literal without shell syntax or whitespace")
		}
		value = v
	}
	if s.Err() != nil {
		return "", errors.New("llmbroker: cannot parse environment file")
	}
	if !found {
		return "", errors.New("llmbroker: key is missing from environment file")
	}
	return value, nil
}
