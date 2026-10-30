package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

// validateEvidenceJSON refuses ambiguous receipts before typed decoding. Go's
// struct decoder otherwise accepts duplicate and case-folded field aliases.
// Null remains meaningful for missing grades and unknown measured usage.
func validateEvidenceJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 32 {
			return errors.New("evidence nesting bound")
		}
		t, e := d.Token()
		if e != nil {
			return e
		}
		switch v := t.(type) {
		case json.Delim:
			switch v {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					key, e := d.Token()
					if e != nil {
						return e
					}
					s, ok := key.(string)
					if !ok {
						return errors.New("evidence object key required")
					}
					s = strings.ToLower(s)
					if seen[s] {
						return errors.New("duplicate evidence field")
					}
					seen[s] = true
					if e = walk(depth + 1); e != nil {
						return e
					}
				}
			case '[':
				for d.More() {
					if e = walk(depth + 1); e != nil {
						return e
					}
				}
			default:
				return errors.New("invalid evidence delimiter")
			}
			_, e = d.Token()
			return e
		case json.Number:
			f, e := strconv.ParseFloat(string(v), 64)
			if e != nil || math.IsInf(f, 0) || math.IsNaN(f) {
				return errors.New("nonfinite evidence number")
			}
		}
		return nil
	}
	if e := walk(0); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("one evidence value required")
	}
	return nil
}
