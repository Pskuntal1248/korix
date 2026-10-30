// Package configfile supports only an explicit non-secret flat JSON config in
// its own run-owned volume. No source/host files or caller scripts are read.
package configfile

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/application"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
)

type Config struct {
	Service string            `yaml:"service" json:"service"`
	Volume  string            `yaml:"volume" json:"volume"`
	File    string            `yaml:"file" json:"file"`
	Values  map[string]string `yaml:"values" json:"-"`
}
type Plan struct {
	Config Config   `json:"config"`
	Mount  string   `json:"mount"`
	Keys   []string `json:"keys"`
	SHA256 string   `json:"sha256"`
}

//go:embed helper.py
var Script string

func Prepare(c Config, g application.ComposePlan) (Plan, error) {
	p := Plan{Config: c}
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,119}$`).MatchString(path.Base(c.File)) || strings.HasSuffix(c.File, ".korix-write") {
		return p, errors.New("bounded explicit root filename required")
	}
	if len(c.Values) == 0 || application.ValidateEnvironment(c.Values) != nil {
		return p, errors.New("explicit bounded non-secret config values required")
	}
	for _, m := range g.Mounts[c.Service] {
		if m.Volume == c.Volume && !m.ReadOnly && path.Dir(c.File) == m.Target && path.Clean(c.File) == c.File && !strings.ContainsAny(c.File, "\x00\r\n") {
			p.Mount = m.Target
		}
	}
	if p.Mount == "" || path.Base(c.File) == "." {
		return p, errors.New("JSON config needs admitted writable volume-root file")
	}
	for service, mounts := range g.Mounts {
		for _, m := range mounts {
			if service != c.Service && m.Volume == c.Volume {
				return p, errors.New("config volume cannot be shared")
			}
		}
	}
	p.Config.Values = map[string]string{}
	for k, v := range c.Values {
		p.Config.Values[k] = v
		p.Keys = append(p.Keys, k)
	}
	sort.Strings(p.Keys)
	encoded, _ := json.Marshal(p.Config.Values)
	p.SHA256 = fmt.Sprintf("%x", sha256.Sum256(encoded))
	return p, nil
}

type Exec func(context.Context, ...string) (string, error)

func Run(c context.Context, p Plan, operation, key, value string, exec Exec) (map[string]string, error) {
	if operation != "seed" && operation != "read" && operation != "set" && operation != "remove" {
		return nil, errors.New("fixed config operation required")
	}
	if operation == "set" || operation == "remove" {
		if _, ok := p.Config.Values[key]; !ok || application.ValidateEnvironment(map[string]string{key: value}) != nil {
			return nil, errors.New("config key/value outside scope")
		}
	}
	data, _ := json.Marshal(p.Config.Values)
	out, e := exec(c, "python3", "-c", Script, p.Config.File, operation, string(data), key, value)
	if e != nil || len(out) > 65536 {
		return nil, errors.New("JSON config helper unavailable")
	}
	var reply struct {
		Values map[string]string `json:"values"`
	}
	d := json.NewDecoder(bytes.NewBufferString(out))
	d.DisallowUnknownFields()
	if d.Decode(&reply) != nil || reply.Values == nil || len(reply.Values) > len(p.Config.Values) {
		return nil, errors.New("JSON config confirmation invalid")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, errors.New("extra JSON helper output")
	}
	for k := range reply.Values {
		if _, ok := p.Config.Values[k]; !ok {
			return nil, errors.New("JSON config keys changed")
		}
	}
	if operation == "seed" {
		if len(reply.Values) != len(p.Config.Values) {
			return nil, errors.New("seed keys missing")
		}
		for k, v := range p.Config.Values {
			if reply.Values[k] != v {
				return nil, errors.New("config seed content mismatch")
			}
		}
	}
	_, setPresent := reply.Values[key]
	if operation == "set" && (!setPresent || reply.Values[key] != value) {
		return nil, errors.New("config set readback mismatch")
	}
	if operation == "remove" {
		if _, exists := reply.Values[key]; exists {
			return nil, errors.New("config key deletion unconfirmed")
		}
	}
	if application.ValidateEnvironment(reply.Values) != nil {
		return nil, errors.New("JSON config confirmation invalid")
	}
	return reply.Values, nil
}
