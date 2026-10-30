package dockercli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// ResetTopologyDigest hashes an actual selected invariant projection, replacing
// only exact run-owned resource prefixes with logical identities. It refuses
// host/external networks and bind mounts instead of erasing them. This is not
// network policy, volume-content or process-state verification.
func ResetTopologyDigest(ctx context.Context, x Exec, name, runID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if x == nil || name == "" || !ValidRunID(runID) {
		return "", errors.New("owned reset topology required")
	}
	snapshot, err := InvariantSnapshot(ctx, x, name)
	if err != nil {
		return "", err
	}
	lines := strings.Split(snapshot, "\n")
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(lines[0]), &fields) != nil {
		return "", errors.New("reset topology fields unavailable")
	}
	normalizeNet := func(name string) (string, error) {
		if name == "none" {
			return "none", nil
		}
		if name == "korix-control-"+runID {
			return "run-control-network", nil
		}
		prefix := "korix-net-" + runID
		if name == prefix {
			return "run-network", nil
		}
		if strings.HasPrefix(name, prefix+"-") {
			return "run-network-" + strings.TrimPrefix(name, prefix+"-"), nil
		}
		return "", errors.New("reset topology contains unowned network")
	}
	var mode string
	if json.Unmarshal(fields["network_mode"], &mode) != nil {
		return "", errors.New("reset network unavailable")
	}
	mode, err = normalizeNet(mode)
	if err != nil {
		return "", err
	}
	fields["network_mode"], _ = json.Marshal(mode)
	canonical, _ := json.Marshal(fields)
	rest := []string{}
	seen := map[string]bool{}
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		var normalized string
		if strings.HasPrefix(line, "network ") {
			var network string
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "network ")), &network) != nil {
				return "", errors.New("reset network invalid")
			}
			network, err = normalizeNet(network)
			if err != nil {
				return "", err
			}
			raw, _ := json.Marshal(network)
			normalized = "network " + string(raw)
		} else if strings.HasPrefix(line, "mount ") {
			var mount []json.RawMessage
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "mount ")), &mount) != nil || len(mount) != 4 {
				return "", errors.New("reset mount invalid")
			}
			var kind, volume string
			if json.Unmarshal(mount[0], &kind) != nil || json.Unmarshal(mount[1], &volume) != nil {
				return "", errors.New("reset mount identity invalid")
			}
			switch kind {
			case "tmpfs":
				if volume != "" {
					return "", errors.New("reset tmpfs identity invalid")
				}
			case "volume":
				prefix := "korix-" + runID + "-"
				if !strings.HasPrefix(volume, prefix) || len(volume) == len(prefix) {
					return "", errors.New("reset volume unowned")
				}
				volume = "run-volume-" + strings.TrimPrefix(volume, prefix)
			default:
				return "", errors.New("unsupported reset mount type")
			}
			mount[1], _ = json.Marshal(volume)
			raw, _ := json.Marshal(mount)
			normalized = "mount " + string(raw)
		} else {
			return "", errors.New("reset topology invalid")
		}
		if seen[normalized] {
			return "", errors.New("duplicate reset topology record")
		}
		seen[normalized] = true
		rest = append(rest, normalized)
	}
	sort.Strings(rest)
	raw := string(canonical) + "\n" + strings.Join(rest, "\n")
	digest := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(digest[:]), nil
}
