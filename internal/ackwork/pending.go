package ackwork

import "context"

// Pending owns its report until Wait joins its writer. It never retries a POST.
type Pending struct {
	cancel context.CancelFunc
	done   chan struct{}
	report Report
	err    error
}

func Start(parent context.Context, p Plan, base string, sink func(Event) error) *Pending {
	ctx, cancel := context.WithCancel(parent)
	w := &Pending{cancel: cancel, done: make(chan struct{})}
	go func() { defer close(w.done); w.report, w.err = Execute(ctx, p, func() string { return base }, sink) }()
	return w
}
func (w *Pending) Cancel() { w.cancel() }
func (w *Pending) Wait(ctx context.Context) (*Report, error) {
	select {
	case <-w.done:
	case <-ctx.Done():
		w.cancel()
		<-w.done
	}
	return &w.report, w.err
}
