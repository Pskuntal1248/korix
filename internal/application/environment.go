package application

import (
	"errors"
	"regexp"
	"strings"
)

var environmentKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

// ValidateEnvironment supports only explicit safe test configuration. This is
// a shape filter, not detection of arbitrary credentials hidden in free text.
func ValidateEnvironment(env map[string]string) error {
	if len(env) > 64 {
		return errors.New("initial environment exceeds64fields")
	}
	bytes := 0
	for k, v := range env {
		upper := strings.ToUpper(k)
		if !environmentKey.MatchString(k) || strings.HasPrefix(upper, "KORIX_") {
			return errors.New("initial environment key invalid/reserved")
		}
		for _, s := range []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL", "AUTHORIZATION", "COOKIE"} {
			if strings.Contains(upper, s) {
				return errors.New("credential-looking initial environment key refused")
			}
		}
		if len(v) > 4096 || strings.ContainsAny(v, "\x00\r\n") || strings.Contains(v, "$") || strings.Contains(v, "@") {
			return errors.New("initial environment value requires bounded literal non-secret string")
		}
		bytes += len(k) + len(v)
	}
	if bytes > 32<<10 {
		return errors.New("initial environment exceeds32KiB")
	}
	return nil
}
