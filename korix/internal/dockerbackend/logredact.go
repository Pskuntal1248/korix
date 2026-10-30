package dockerbackend

import "regexp"

var (
	// NAME=value or NAME: value where NAME contains a credential-looking word.
	logSecretKV = regexp.MustCompile(`(?i)([A-Za-z0-9_.-]*(?:key|secret|token|passw(?:or)?d|credential|auth)[A-Za-z0-9_.-]*)(["']?\s*[=:]\s*["']?)[^\s"',;]+`)
	logBearer   = regexp.MustCompile(`(?i)(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
	logURLCred  = regexp.MustCompile(`([a-z][a-z0-9+.-]*://[^/\s:@]+):[^@\s/]+@`)
)

// redactLog masks obvious credentials in a log tail. BEST EFFORT ONLY: it
// matches common shapes and cannot recognise an arbitrary secret. The tail is
// shown only in the local startup-failure message and must never be sent to an
// agent; do not treat the result as safe to share.
func redactLog(s string) string {
	s = logURLCred.ReplaceAllString(s, "$1:<redacted>@")
	s = logBearer.ReplaceAllString(s, "$1 <redacted>")
	return logSecretKV.ReplaceAllString(s, "$1$2<redacted>")
}
