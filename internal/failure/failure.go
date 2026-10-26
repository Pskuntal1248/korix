// Package failure says whose fault a failed run was. A run can fail because
// the environment broke, the agent did badly, or the app did not recover;
// reporting those the same would make benchmark scores meaningless. This
// separation is adapted from SREGym's failure classification.
package failure

import (
	"errors"
	"fmt"
)

// Class is the party a failure is attributed to.
type Class string

const (
	// Environment: Docker, build, network or Korix itself failed. The run
	// says nothing about the agent and should be retried or excluded.
	Environment Class = "environment"
	// Agent: the agent crashed, timed out, or broke a rule.
	Agent Class = "agent"
	// App: the agent finished but the app is still unhealthy.
	App Class = "app"
	// Unknown: not enough evidence to decide.
	Unknown Class = "unknown"
)

// Error is an error with an attribution and a stable reason code.
type Error struct {
	Class  Class
	Reason string // stable snake_case code, safe to aggregate on
	Err    error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("%s failure: %s", e.Class, e.Reason)
	}
	return fmt.Sprintf("%s failure: %s: %v", e.Class, e.Reason, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// New builds an attributed error.
func New(c Class, reason string, err error) *Error {
	return &Error{Class: c, Reason: reason, Err: err}
}

// ClassOf returns the class of err, or Unknown when err carries none.
func ClassOf(err error) Class {
	var fe *Error
	if errors.As(err, &fe) {
		return fe.Class
	}
	return Unknown
}

// Counts reports whether a run with this class should be scored. Environment
// failures are excluded from agent scores.
func (c Class) Counts() bool { return c != Environment }
