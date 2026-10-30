package dockercli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// ResetNetworkFormat omits generated ID/subnet/gateway/member addresses. It is
// a selected network-policy identity, not a proof of full firewall/IPAM state.
const ResetNetworkFormat = `{"labels":{{json .Labels}},"driver":{{json .Driver}},"scope":{{json .Scope}},"internal":{{json .Internal}},"attachable":{{json .Attachable}},"ingress":{{json .Ingress}},"ipv6":{{json .EnableIPv6}},"options":{{json .Options}},"ipam_driver":{{json .IPAM.Driver}},"ipam_options":{{json .IPAM.Options}}}`

func ResetNetworkDigest(ctx context.Context, x Exec, name, runID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if x == nil || !ValidRunID(runID) || (name != "korix-net-"+runID && name != "korix-control-"+runID) {
		return "", errors.New("fixed owned reset network required")
	}
	out, err := x(ctx, "network", "inspect", "--format", ResetNetworkFormat, name)
	if err != nil || len(out) > 16384 {
		return "", errors.New("reset network observation unavailable")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(out), &fields) != nil || len(fields) != 10 {
		return "", errors.New("reset network fields unavailable")
	}
	var v struct {
		Labels      map[string]string `json:"labels"`
		Driver      string            `json:"driver"`
		Scope       string            `json:"scope"`
		Internal    bool              `json:"internal"`
		Attachable  bool              `json:"attachable"`
		Ingress     bool              `json:"ingress"`
		IPv6        bool              `json:"ipv6"`
		Options     map[string]string `json:"options"`
		IPAMDriver  string            `json:"ipam_driver"`
		IPAMOptions map[string]string `json:"ipam_options"`
	}
	for _, key := range []string{"labels", "driver", "scope", "internal", "attachable", "ingress", "ipv6", "options", "ipam_driver", "ipam_options"} {
		value, exists := fields[key]
		if !exists || (key != "options" && key != "ipam_options" && string(value) == "null") {
			return "", errors.New("reset network value missing")
		}
	}
	if json.Unmarshal([]byte(out), &v) != nil || v.Labels[LabelRun] != runID || v.Labels[LabelManaged] != "true" || v.Labels[LabelRole] != "network" || v.Driver != "bridge" || v.Scope != "local" || v.IPAMDriver == "" {
		return "", errors.New("reset network identity invalid")
	}
	v.Labels = nil
	raw, err := json.Marshal(v)
	if err != nil {
		return "", errors.New("reset network encoding unavailable")
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}
