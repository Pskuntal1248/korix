package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// decodeRequest rejects duplicate selectors, null string arguments and trailing
// values before typed decoding. Neither transport may silently select the last
// of conflicting mutation arguments. A depth bound avoids recursive framing DoS.
func decodeRequest(raw []byte) (Request, error) {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 16 {
			return errors.New("request nesting bound")
		}
		tok, err := d.Token()
		if err != nil {
			return err
		}
		if tok == nil {
			return errors.New("null request value")
		}
		if delim, ok := tok.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					key, e := d.Token()
					if e != nil {
						return e
					}
					k, ok := key.(string)
					k = strings.ToLower(k)
					if !ok || seen[k] {
						return errors.New("duplicate request field")
					}
					seen[k] = true
					if e = walk(depth + 1); e != nil {
						return e
					}
				}
			case '[':
				for d.More() {
					if e := walk(depth + 1); e != nil {
						return e
					}
				}
			default:
				return errors.New("invalid request delimiter")
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	if err := walk(0); err != nil {
		return Request{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return Request{}, errors.New("trailing request value")
	}
	var r Request
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Request{}, err
	}
	return r, nil
}
