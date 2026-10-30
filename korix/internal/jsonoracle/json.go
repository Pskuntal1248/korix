// Package jsonoracle compares independent HTTP data evidence. It rejects
// duplicate object members and preserves numeric precision. No caller code.
package jsonoracle

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

const MaxBytes = 1 << 20

func Decode(raw string) (any, error) {
	if len(raw) > MaxBytes {
		return nil, errors.New("JSON exceeds evidence bound")
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	v, e := value(d, 0)
	if e != nil {
		return nil, e
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, errors.New("single JSON document required")
	}
	return v, nil
}
func value(d *json.Decoder, depth int) (any, error) {
	if depth > 32 {
		return nil, errors.New("JSON depth bound")
	}
	t, e := d.Token()
	if e != nil {
		return nil, e
	}
	if delim, ok := t.(json.Delim); ok {
		switch delim {
		case '{':
			m := map[string]any{}
			for d.More() {
				key, e := d.Token()
				if e != nil {
					return nil, e
				}
				k, ok := key.(string)
				if !ok {
					return nil, errors.New("object key")
				}
				if _, ok = m[k]; ok {
					return nil, errors.New("duplicate JSON member")
				}
				v, e := value(d, depth+1)
				if e != nil {
					return nil, e
				}
				m[k] = v
			}
			_, e = d.Token()
			return m, e
		case '[':
			a := []any{}
			for d.More() {
				v, e := value(d, depth+1)
				if e != nil {
					return nil, e
				}
				a = append(a, v)
			}
			_, e = d.Token()
			return a, e
		}
		return nil, errors.New("unexpected delimiter")
	}
	if n, ok := t.(json.Number); ok {
		raw := string(n)
		if len(raw) > 256 {
			return nil, errors.New("number precision bound")
		}
		if at := strings.IndexAny(raw, "eE"); at >= 0 {
			ex, e := strconv.Atoi(raw[at+1:])
			if e != nil || ex > 1000 || ex < -1000 {
				return nil, errors.New("number exponent bound")
			}
		}
	}
	return t, nil
}
func equal(a, b any) bool {
	if x, ok := a.(json.Number); ok {
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		ar, aok := new(big.Rat).SetString(string(x))
		br, bok := new(big.Rat).SetString(string(y))
		return aok && bok && ar.Cmp(br) == 0
	}
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !equal(v, w) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}
func Exact(expected, actual string) error {
	a, e := Decode(expected)
	if e != nil {
		return errors.New("invalid expected JSON")
	}
	b, e := Decode(actual)
	if e != nil {
		return errors.New("invalid actual JSON")
	}
	if !equal(a, b) {
		return errors.New("JSON values differ")
	}
	return nil
}

// Records requires stable scalar identity fields and all expected record values.
// Additional unrelated records may be allowed explicitly, but duplicate stable
// identities are always refused. Expected fields are exact, not substring match.
func Records(expected, actual string, keys []string, allowAdditional bool) error {
	if len(keys) == 0 || len(keys) > 8 {
		return errors.New("record identity keys required")
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if k == "" || seen[k] {
			return errors.New("invalid identity keys")
		}
		seen[k] = true
	}
	a, e := Decode(expected)
	if e != nil {
		return errors.New("invalid expected records")
	}
	b, e := Decode(actual)
	if e != nil {
		return errors.New("invalid actual records")
	}
	index := func(v any) (map[string]map[string]any, error) {
		rows, ok := v.([]any)
		if !ok || len(rows) > 1000 {
			return nil, errors.New("records must be bounded object array")
		}
		out := map[string]map[string]any{}
		for _, row := range rows {
			m, ok := row.(map[string]any)
			if !ok {
				return nil, errors.New("record object required")
			}
			parts := []any{}
			for _, k := range keys {
				v, ok := m[k]
				if !ok || v == nil {
					return nil, errors.New("identity missing")
				}
				switch x := v.(type) {
				case string, bool:
					parts = append(parts, x)
				case json.Number:
					r, ok := new(big.Rat).SetString(string(x))
					if !ok {
						return nil, errors.New("invalid identity")
					}
					parts = append(parts, map[string]string{"number": r.RatString()})
				default:
					return nil, errors.New("identity must be scalar")
				}
			}
			buf, _ := json.Marshal(parts)
			id := string(buf)
			if _, ok := out[id]; ok {
				return nil, errors.New("duplicate record identity")
			}
			out[id] = m
		}
		return out, nil
	}
	original, e := index(a)
	if e != nil {
		return e
	}
	current, e := index(b)
	if e != nil {
		return e
	}
	if len(original) == 0 {
		return errors.New("expected records cannot be empty")
	}
	if !allowAdditional && len(original) != len(current) {
		return errors.New("record count changed")
	}
	ids := []string{}
	for id := range original {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		got, ok := current[id]
		if !ok || !equal(original[id], got) {
			return errors.New("original record missing or changed")
		}
	}
	return nil
}

// IsValid permits schema validation without executing a request.
func IsValid(raw string) bool {
	_, e := Decode(raw)
	return e == nil && len(bytes.TrimSpace([]byte(raw))) > 0
}
