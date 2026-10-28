package dockercli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strings"
)

// The projection deliberately excludes env, labels' arbitrary values, host paths,
// app content, process state and dynamic port/IP addresses. Not a full inspect.
const InvariantFormat = `{"image":{{json .Image}},"memory":{{json .HostConfig.Memory}},"nano_cpus":{{json .HostConfig.NanoCPUs}},"pids":{{json .HostConfig.PidsLimit}},"readonly":{{json .HostConfig.ReadonlyRootfs}},"privileged":{{json .HostConfig.Privileged}},"network_mode":{{json .HostConfig.NetworkMode}},"cap_add":{{json .HostConfig.CapAdd}},"cap_drop":{{json .HostConfig.CapDrop}},"security_opt":{{json .HostConfig.SecurityOpt}},"tmpfs":{{json .HostConfig.Tmpfs}}}
{{range $name,$config := .NetworkSettings.Networks}}network {{json $name}}
{{end}}{{range .Mounts}}mount {{json .Type}} {{json .Name}} {{json .Destination}} {{json .RW}}
{{end}}`

// InvariantSnapshot retains normalized selected topology only in controller
// memory. Missing/oversized/malformed state is unverifiable, not a violation.
func InvariantSnapshot(ctx context.Context, e Exec, name string) (string, error) {
	out, err := e(ctx, "container", "inspect", "--format", InvariantFormat, name)
	if err != nil || len(out) > 65536 {
		return "", errors.New("runtime invariant observation unavailable")
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) == 0 {
		return "", errors.New("runtime invariant observation empty")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(lines[0]), &fields) != nil || len(fields) != 11 {
		return "", errors.New("runtime invariant fields unavailable")
	}
	var image string
	if json.Unmarshal(fields["image"], &image) != nil || !imageIDPattern.MatchString(image) {
		return "", errors.New("runtime image invariant unavailable")
	}
	for _, k := range []string{"memory", "nano_cpus"} {
		var n json.Number
		d := json.NewDecoder(bytes.NewReader(fields[k]))
		d.UseNumber()
		if d.Decode(&n) != nil {
			return "", errors.New("runtime resource invariant unavailable")
		}
		if _, e := n.Int64(); e != nil {
			return "", errors.New("runtime resource invariant invalid")
		}
	}
	for _, k := range []string{"readonly", "privileged"} {
		var v bool
		if len(fields[k]) == 0 || string(fields[k]) == "null" || json.Unmarshal(fields[k], &v) != nil {
			return "", errors.New("runtime isolation invariant unavailable")
		}
	}

	if string(fields["pids"]) != "null" {
		var n int64
		if json.Unmarshal(fields["pids"], &n) != nil {
			return "", errors.New("runtime pids invalid")
		}
	}
	var mode string
	if json.Unmarshal(fields["network_mode"], &mode) != nil || mode == "" {
		return "", errors.New("runtime network mode invalid")
	}
	for _, k := range []string{"cap_add", "cap_drop", "security_opt"} {
		var a []string
		if len(fields[k]) == 0 || json.Unmarshal(fields[k], &a) != nil {
			return "", errors.New("runtime security field invalid")
		}
		sort.Strings(a)
		fields[k], _ = json.Marshal(a)
	}
	var tmpfs map[string]string
	if len(fields["tmpfs"]) == 0 || json.Unmarshal(fields["tmpfs"], &tmpfs) != nil {
		return "", errors.New("runtime tmpfs invalid")
	}
	fields["tmpfs"], _ = json.Marshal(tmpfs)

	canonical, _ := json.Marshal(fields)
	rest := []string{}
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "network ") {
			var name string
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "network ")), &name) != nil || name == "" {
				return "", errors.New("network invariant invalid")
			}
			b, _ := json.Marshal(name)
			line = "network " + string(b)
		} else if strings.HasPrefix(line, "mount ") {
			d := json.NewDecoder(strings.NewReader(strings.TrimPrefix(line, "mount ")))
			var typ, name, dest string
			var rw bool
			if d.Decode(&typ) != nil || d.Decode(&name) != nil || d.Decode(&dest) != nil || d.Decode(&rw) != nil || typ == "" || !strings.HasPrefix(dest, "/") {
				return "", errors.New("mount invariant invalid")
			}
			var extra any
			if d.Decode(&extra) != io.EOF {
				return "", errors.New("mount invariant trailing data")
			}
			b, _ := json.Marshal([]any{typ, name, dest, rw})
			line = "mount " + string(b)
		} else {
			return "", errors.New("runtime topology invariant invalid")
		}
		rest = append(rest, line)
	}
	sort.Strings(rest)
	return string(canonical) + "\n" + strings.Join(rest, "\n"), nil
}
