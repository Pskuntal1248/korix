package experiment

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// ScenarioDigest commits the complete private controller declaration, including
// hidden diagnosis. Public JSON intentionally excludes that ground truth and
// must not be used for reset equality. The digest is not agent feedback.
func ScenarioDigest(s *scenario.Scenario) (string, error) {
	if s == nil {
		return "", errors.New("scenario declaration required")
	}
	if err := s.Validate(); err != nil {
		return "", err
	}
	raw, err := yaml.Marshal(s)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:]), nil
}

func (r ResetContract) VerifyScenario(s *scenario.Scenario) error {
	if err := r.Validate(); err != nil {
		return err
	}
	actual, err := ScenarioDigest(s)
	if err != nil {
		return err
	}
	if actual != r.ScenarioSHA256 {
		return errors.New("reset scenario declaration changed")
	}
	return nil
}
