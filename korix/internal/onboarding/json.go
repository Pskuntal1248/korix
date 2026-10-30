package onboarding

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"io"
	"reflect"
	"strings"
)

// JSON uses the exact authored profile field names, including string durations.
// Decode to YAML nodes then use the same strict typed parser, not a parallel
// permissive scenario implementation. Duplicate JSON keys are refused first.
func ParseJSON(b []byte) (Profile, error) {
	var p Profile
	if len(b) > 1<<20 {
		return p, errors.New("profile exceeds1MiB")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	v, e := jsonValue(d)
	if e != nil {
		return p, e
	}
	if _, ok := v.(map[string]any); !ok {
		return p, errors.New("profile must be object")
	}
	if _, e = d.Token(); e != io.EOF {
		return p, errors.New("one JSON profile required")
	}
	raw, e := yaml.Marshal(v)
	if e != nil {
		return p, e
	}
	return Parse(bytes.NewReader(raw))
}
func jsonValue(d *json.Decoder) (any, error) {
	t, e := d.Token()
	if e != nil {
		return nil, e
	}
	switch x := t.(type) {
	case json.Delim:
		switch x {
		case '{':
			m := map[string]any{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return nil, e
				}
				key, ok := k.(string)
				if !ok {
					return nil, errors.New("invalid key")
				}
				if _, ok = m[key]; ok {
					return nil, errors.New("duplicate profile field")
				}
				m[key], e = jsonValue(d)
				if e != nil {
					return nil, e
				}
			}
			_, e = d.Token()
			return m, e
		case '[':
			a := []any{}
			for d.More() {
				v, e := jsonValue(d)
				if e != nil {
					return nil, e
				}
				a = append(a, v)
			}
			_, e = d.Token()
			return a, e
		}
	case json.Number:
		if i, e := x.Int64(); e == nil {
			return i, nil
		}
		return x.Float64()
	}
	return t, nil
}

// ProfileSchema follows YAML tags, not Go's untagged default JSON names. It
// describes input shape only; compilation performs semantic compatibility.
func ProfileSchema() map[string]any { return yamlSchema(reflect.TypeOf(Profile{})) }
func yamlSchema(t reflect.Type) map[string]any {
	if t.Kind() == reflect.Pointer {
		return yamlSchema(t.Elem())
	}
	if t == reflect.TypeOf(scenario.Duration{}) {
		return map[string]any{"type": "string", "description": "Go duration, e.g.30s or3m"}
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": yamlSchema(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": yamlSchema(t.Elem())}
	case reflect.Struct:
		props := map[string]any{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name := strings.Split(f.Tag.Get("yaml"), ",")[0]
			if name == "" || name == "-" {
				continue
			}
			props[name] = yamlSchema(f.Type)
		}
		return map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	}
	return map[string]any{}
}
