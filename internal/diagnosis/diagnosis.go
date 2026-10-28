// Package diagnosis scores exact authored root-cause labels independently of repair.
package diagnosis

import (
	"errors"
	"regexp"
)

type Expected struct {
	Component string `yaml:"component" json:"-"`
	Cause     string `yaml:"cause" json:"-"`
}
type Submission struct {
	Component string `json:"component"`
	Cause     string `json:"cause"`
}
type Verdict struct {
	Verified  bool   `json:"verified"`
	Submitted bool   `json:"submitted"`
	Passed    bool   `json:"passed"`
	Reason    string `json:"reason"`
	Scope     string `json:"scope"`
}

func Valid(component, cause string) error {
	label := regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)
	if !label.MatchString(component) || !label.MatchString(cause) {
		return errors.New("diagnosis requires bounded component/cause labels")
	}
	return nil
}
func Evaluate(expected Expected, actual *Submission) Verdict {
	v := Verdict{Verified: true, Submitted: actual != nil, Scope: "exact authored component/cause labels; not semantic diagnosis judgment"}
	if actual == nil {
		v.Reason = "diagnosis_missing"
	} else if actual.Component != expected.Component || actual.Cause != expected.Cause {
		v.Reason = "diagnosis_incorrect"
	} else {
		v.Passed = true
		v.Reason = "matched"
	}
	return v
}
