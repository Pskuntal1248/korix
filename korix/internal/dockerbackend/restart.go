package dockerbackend

import (
	"context"
	"errors"
	"fmt"
)

// RestartApp starts/restarts only the controller-selected run app. It preserves
// current configuration and volumes; it is not reset/rebuild or a host command.
func (b *Backend) RestartApp(ctx context.Context) (string, error) {
	if b.name == "" {
		return "", errors.New("restart before setup")
	}
	st, e := b.state(ctx)
	if e != nil {
		return "", e
	}
	command := "restart"
	if !st.Running {
		command = "start"
	}
	if _, e = b.Exec(ctx, command, b.name); e != nil {
		return "", errors.New("app restart failed")
	}
	st, e = b.state(ctx)
	if e != nil || !st.Running {
		return "", errors.New("app running state not confirmed")
	}
	addr, e := b.publishedAddr(ctx)
	if e != nil {
		return "", e
	}
	old := b.CheckEnv()
	if old == nil {
		return "", errors.New("app check environment missing")
	}
	next := *old
	next.BaseURL = "http://" + addr
	next.Stopped = b.stoppedHook
	b.setEnv(&next)
	b.addr = addr
	return fmt.Sprintf("App %s completed; running state confirmed. Current configuration and run volumes retained; functional recovery is independently graded.", command), nil
}
