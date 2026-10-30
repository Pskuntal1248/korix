package scenario

import (
	"errors"
	"fmt"
)

// RuntimeFaultCombinations rejects compositions the installed controller cannot
// preserve/confirm independently. Pure check, no project/runtime/secret access.
func RuntimeFaultCombinations(faults []Fault) error {
	configKeys := map[string]bool{}
	for i, f := range faults {
		if f.Type == FaultNetworkIsolation || f.Type == FaultCPUQuota {
			for j, other := range faults {
				if i != j && other.Target == f.Target {
					return fmt.Errorf("%s needs an isolated target; multiple faults on %s unsupported", f.Type, f.Target)
				}
			}
		}
		if f.Type == FaultConfigKeyMissing || (f.Type == FaultConfigFailure && f.ConfigSource() == "file") {
			key := f.Target + "\x00" + f.Params["key"]
			if configKeys[key] {
				return errors.New("multiple JSON config faults on one declared key unsupported")
			}
			configKeys[key] = true
		}
	}
	return nil
}
