package application

import (
	"errors"
	"strings"
)

// Explicit operator-trusted startup argv, never parsed by a controller shell.
// Args may themselves name an interpreter; this is NOT code isolation.
func ValidateCommand(argv []string) error {
	if argv == nil {
		return nil
	}
	if len(argv) < 1 || len(argv) > 32 {
		return errors.New("command needs1..32args")
	}
	total := 0
	for i, v := range argv {
		if (i == 0 && strings.TrimSpace(v) == "") || len(v) > 4096 || strings.ContainsAny(v, "\x00\r\n$") {
			return errors.New("command needs bounded literal args without interpolation")
		}
		total += len(v)
	}
	if total > 16384 {
		return errors.New("command exceeds16KiB")
	}
	return nil
}
