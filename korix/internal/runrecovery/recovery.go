// Package runrecovery reconciles explicitly selected abandoned local runs.
// It never resumes an agent, rewrites grades or prunes daemon-wide resources.
package runrecovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Pskuntal1248/korix/internal/dockercli"
)

const Version = "korix/runtime-owner-v1alpha1"

type Owner struct {
	APIVersion string `json:"api_version"`
	RunID      string `json:"run_id"`
}
type Resource struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}
type Plan struct {
	RunID      string     `json:"run_id"`
	Resources  []Resource `json:"resources"`
	SHA256     string     `json:"sha256"`
	DeleteData bool       `json:"delete_data"`
}
type Event struct {
	RunID    string    `json:"run_id"`
	Stage    string    `json:"stage"`
	Resource *Resource `json:"resource,omitempty"`
	Status   string    `json:"status,omitempty"`
}

var objectID = regexp.MustCompile(`^[a-f0-9]{64}$`)
var volumeID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,200}$`)

func queries(run string) [][]string {
	f := []string{"--filter", "label=" + dockercli.LabelRun + "=" + run, "--filter", "label=" + dockercli.LabelManaged + "=true"}
	return [][]string{append([]string{"ps", "-aq", "--no-trunc"}, f...), append([]string{"network", "ls", "-q", "--no-trunc"}, f...), append([]string{"volume", "ls", "-q"}, f...)}
}
func inspect(ctx context.Context, x dockercli.Exec, run, kind, id string) (Resource, error) {
	r := Resource{Kind: kind, ID: id}
	if (kind == "volume" && !volumeID.MatchString(id)) || (kind != "volume" && !objectID.MatchString(id)) {
		return r, errors.New("invalid recovery resource identifier")
	}
	format := `{"ID":{{json .Id}},"Name":{{json .Name}},"Labels":{{json .Labels}}}`
	if kind == "container" {
		format = `{"ID":{{json .Id}},"Name":{{json .Name}},"Labels":{{json .Config.Labels}}}`
	}
	if kind == "volume" {
		format = `{"ID":{{json .Name}},"Name":{{json .Name}},"Labels":{{json .Labels}}}`
	}
	out, e := x(ctx, kind, "inspect", "--format", format, id)
	var v struct {
		ID, Name string
		Labels   map[string]string
	}
	if e != nil || len(out) > 8192 || json.Unmarshal([]byte(out), &v) != nil || v.ID != id || v.Labels[dockercli.LabelRun] != run || v.Labels[dockercli.LabelManaged] != "true" {
		return r, errors.New("recovery resource ownership unverified")
	}
	r.Name = strings.TrimPrefix(v.Name, "/")
	r.Role = v.Labels[dockercli.LabelRole]
	if !strings.HasPrefix(r.Name, "korix-") || !strings.Contains(r.Name, run) || !regexp.MustCompile(`^[a-z0-9_-]+$`).MatchString(r.Name) {
		return r, errors.New("unexpected recovery resource name")
	}
	return r, nil
}
func Discover(ctx context.Context, x dockercli.Exec, owner Owner, deleteData bool) (Plan, error) {
	p := Plan{RunID: owner.RunID, Resources: []Resource{}, DeleteData: deleteData}
	if owner.APIVersion != Version || !dockercli.ValidRunID(owner.RunID) {
		return p, errors.New("invalid recorded runtime owner")
	}
	for i, q := range queries(owner.RunID) {
		out, e := x(ctx, q...)
		if e != nil || len(out) > 65536 {
			return p, errors.New("recovery inventory unavailable")
		}
		ids := strings.Fields(out)
		if len(ids) > 128 {
			return p, errors.New("recovery inventory exceeds128resources per kind")
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] {
				return p, errors.New("duplicate recovery inventory")
			}
			seen[id] = true
			r, e := inspect(ctx, x, owner.RunID, []string{"container", "network", "volume"}[i], id)
			if e != nil {
				return p, e
			}
			p.Resources = append(p.Resources, r)
		}
	}
	sort.Slice(p.Resources, func(i, j int) bool { a, b := p.Resources[i], p.Resources[j]; return a.Kind+"/"+a.ID < b.Kind+"/"+b.ID })
	raw, _ := json.Marshal(p)
	sum := sha256.Sum256(raw)
	p.SHA256 = hex.EncodeToString(sum[:])
	return p, nil
}

// Apply requires a fresh plan and a durable start before any removal. Images and
// build caches remain untouched. Volume deletion is independently explicit.
func Apply(ctx context.Context, x dockercli.Exec, owner Owner, deleteData bool, confirm string, sink func(Event) error) (Plan, error) {
	p, e := Discover(ctx, x, owner, deleteData)
	if e != nil {
		return p, e
	}
	if confirm == "" || confirm != p.SHA256 || sink == nil {
		return p, errors.New("current recovery plan confirmation required")
	}
	emit := func(stage string, r *Resource, status string) error {
		return sink(Event{RunID: owner.RunID, Stage: stage, Resource: r, Status: status})
	}
	if e = emit("start", nil, "pending"); e != nil {
		return p, e
	}
	for _, kind := range []string{"container", "network", "volume"} {
		for _, r := range p.Resources {
			if r.Kind != kind || kind == "volume" && !deleteData {
				continue
			}
			now, e := inspect(ctx, x, owner.RunID, kind, r.ID)
			if e != nil || now != r {
				return p, errors.New("resource changed after recovery confirmation")
			}
			if kind == "volume" {
				out, e := x(ctx, "ps", "-aq", "--no-trunc", "--filter", "volume="+r.Name)
				if e != nil || strings.TrimSpace(out) != "" {
					return p, errors.New("volume attachment unavailable or still in use")
				}
			}
			if e = emit("remove_intent", &r, "pending"); e != nil {
				return p, e
			}
			args := []string{kind, "rm", r.ID}
			if kind == "container" {
				args = []string{"rm", "-f", r.ID}
			}
			if _, e = x(ctx, args...); e != nil {
				_ = emit("remove_failed", &r, "unknown")
				return p, errors.New("resource removal failed; inspect current inventory before retry")
			}
			if e = emit("remove_returned", &r, "unverified"); e != nil {
				return p, e
			}
		}
	}
	final, e := Discover(ctx, x, owner, deleteData)
	if e != nil {
		return p, e
	}
	for _, r := range final.Resources {
		if r.Kind != "volume" || deleteData {
			return final, errors.New("recovery resources remain")
		}
	}
	status := "runtime_absent_data_retained"
	if len(final.Resources) == 0 {
		status = "selected_resources_absent"
	}
	if e = emit("verified", nil, status); e != nil {
		return final, fmt.Errorf("absence observed but evidence incomplete: %w", e)
	}
	return final, nil
}
