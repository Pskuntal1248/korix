package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"github.com/Pskuntal1248/korix/internal/runner"
)

const RunningStateFormat = `{"running":{{json .State.Running}}}`

func (b *Backend) VerifyServiceLiveness(c context.Context) (runner.ServiceLiveness, error) {
	r := runner.ServiceLiveness{}
	if b.name == "" {
		return r, errors.New("service liveness before setup")
	}
	out, e := b.Exec(c, "container", "inspect", "--format", RunningStateFormat, b.name)
	if e != nil || len(out) > 1024 {
		return r, errors.New("selected running state unavailable")
	}
	value, e := jsonoracle.Decode(out)
	fields, ok := value.(map[string]any)
	if e != nil || !ok || len(fields) != 1 {
		return r, errors.New("selected running state unavailable")
	}
	running, ok := fields["running"].(bool)
	if !ok {
		return r, errors.New("selected running state unavailable")
	}
	r.Verified = true
	r.ServicesChecked = 1
	r.Passed = running
	if !running {
		r.Stopped = []string{"app"}
	}
	return r, nil
}
