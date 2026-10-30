package scenario

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// InputsDigest is the canonical content binding of the declared build/source
// inputs: a digest over sorted (path, content digest) pairs. A measured
// profile binds this so scored admission can prove the measurement ran
// against the same source/build inputs, not merely the same config paths.
// Missing or unreadable inputs fail closed.
func InputsDigest(root string, inputs []string) (string, error) {
	sorted := append([]string(nil), inputs...)
	sort.Strings(sorted)
	h := sha256.New()
	for _, in := range sorted {
		if in == "" || filepath.IsAbs(in) {
			return "", fmt.Errorf("invalid input path %q", in)
		}
		b, e := os.ReadFile(filepath.Join(root, in))
		if e != nil {
			return "", fmt.Errorf("declared input %q unreadable: %v", in, e)
		}
		c := sha256.Sum256(b)
		h.Write([]byte(in))
		h.Write([]byte{0})
		h.Write(c[:])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
