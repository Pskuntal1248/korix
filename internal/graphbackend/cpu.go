package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"strconv"
)

func (b *Backend) observedCPU(c context.Context, id string) (int64, error) {
	out, e := b.Exec(c, "container", "inspect", "--format", "{{json .HostConfig.NanoCpus}}", "korix-app-"+b.RunID+"-"+id)
	var n int64
	if e != nil || json.Unmarshal([]byte(out), &n) != nil || n <= 0 {
		return 0, errors.New("CPU quota unavailable")
	}
	return n, nil
}
func (b *Backend) updateCPU(c context.Context, id string, n int64) error {
	if e := b.isolationOwned(c, id); e != nil {
		return e
	}
	if n <= 0 || n > b.originalCPU[id] {
		return errors.New("CPU outside original policy")
	}
	if _, e := b.Exec(c, "update", "--cpus", strconv.FormatFloat(float64(n)/1e9, 'f', -1, 64), "korix-app-"+b.RunID+"-"+id); e != nil {
		return errors.New("CPU update failed")
	}
	actual, e := b.observedCPU(c, id)
	if e != nil || actual != n {
		return errors.New("CPU update unconfirmed")
	}
	return nil
}
func (b *Backend) injectCPU(c context.Context, f scenario.Fault) (runner.Injection, error) {
	v := runner.Injection{FaultID: f.ID}
	n, e := scenario.CPUQuota(f)
	if e != nil {
		return v, e
	}
	if b.cpuFault[f.Target] != 0 || n >= b.originalCPU[f.Target] {
		return v, errors.New("CPU fault must reduce declared original quota once")
	}
	before, e := b.observedCPU(c, f.Target)
	if e != nil || before != b.originalCPU[f.Target] {
		return v, errors.New("original CPU quota unconfirmed")
	}
	if e = b.updateCPU(c, f.Target, n); e != nil {
		return v, e
	}
	b.cpuFault[f.Target] = n
	v.Applied = true
	v.Evidence = "dependency CPU quota reduced and inspected; throttling and functional symptom require independent evidence"
	return v, nil
}
func (b *Backend) RestoreServiceCPU(c context.Context, id string) (string, error) {
	if b.cpuFault[id] == 0 {
		return "", errors.New("no confirmed injected CPU fault")
	}
	if e := b.updateCPU(c, id, b.originalCPU[id]); e != nil {
		return "", e
	}
	return "original admitted CPU quota restored; no limits removed or expanded", nil
}
