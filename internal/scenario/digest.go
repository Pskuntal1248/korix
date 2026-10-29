package scenario

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// AppDigest is the canonical identity of the app setup a scenario builds
// and runs (build context, dockerfile, ports, health, env, writable paths).
// Bootstrap records it on the measured profile candidate; scored admission
// requires the run's scenario to carry the identical digest, so a footprint
// measured under one setup is never applied to another.
func AppDigest(a App) (string, error) {
	b, e := json.Marshal(a)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// WorkloadDigest is the canonical identity of the load window the
// measurement exercised. Scored admission requires an exact match: a
// footprint measured under one workload says nothing about another.
func WorkloadDigest(w *Workload) (string, error) {
	b, e := json.Marshal(w)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
