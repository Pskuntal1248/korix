package scenario

import "fmt"

// Describe is the one-line effective form of a fault, with defaults made
// visible so a plan never hides what will actually run.
func (f Fault) Describe() string {
	base := fmt.Sprintf("%s on %s (id %s)", f.Type, f.Target, f.ID)
	if f.Type == FaultConfigFailure {
		// The value is never printed: config values can be credentials.
		out := fmt.Sprintf("%s, set %s=<redacted> in %s", base, f.Params["key"], f.ConfigSource())
		if f.Params["source"] == "" {
			out += " (default)"
		}
		return out
	}
	if f.Type != FaultProcessKill {
		return base
	}
	mode, note := f.Params["mode"], ""
	if mode == "" {
		mode, note = "crash", " (default)"
	}
	out := fmt.Sprintf("%s, mode=%s%s", base, mode, note)
	if mode == "graceful" {
		if g := f.Params["grace"]; g != "" {
			out += ", grace=" + g
		} else {
			out += fmt.Sprintf(", grace=%s (default)", DefaultGrace)
		}
		out += ", stop signal from the image"
	}
	return out
}
