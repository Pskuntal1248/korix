package scenario

import (
	"errors"
	"math"
	"regexp"
	"strconv"
)

// Decimal centicore input avoids float/argument ambiguity. CPU reduction only.
func CPUQuota(f Fault) (int64, error) {
	v := f.Params["cpu"]
	if len(f.Params) != 1 || !regexp.MustCompile(`^[0-9]{1,2}(\.[0-9]{1,2})?$`).MatchString(v) {
		return 0, errors.New("invalid CPU quota")
	}
	n, e := strconv.ParseFloat(v, 64)
	if e != nil || n < 0.01 || n > 64 {
		return 0, errors.New("invalid CPU quota")
	}
	return int64(math.Round(n * 1e9)), nil
}
