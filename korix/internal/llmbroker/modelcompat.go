package llmbroker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// VerifyModelToolSupport confirms, against the provider's public model
// catalog, that the granted model accepts native tool calls. This is a
// non-billing metadata read: it runs BEFORE the attempt is claimed and never
// carries the key. A model absent from the catalog or without "tools" in
// supported_parameters refuses closed - a model that cannot call tools would
// waste the claimed attempt at run time.
func VerifyModelToolSupport(ctx context.Context, model string, client *http.Client, modelsURL string) error {
	if model == "" || modelsURL == "" {
		return errors.New("model compat preflight needs a model and catalog URL")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if e != nil {
		return errors.New("model catalog request unavailable")
	}
	res, e := client.Do(req)
	if e != nil {
		return errors.New("model catalog unavailable; refusing to claim the attempt")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("model catalog did not answer; refusing to claim the attempt")
	}
	var cat struct {
		Data []struct {
			ID                  string   `json:"id"`
			SupportedParameters []string `json:"supported_parameters"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&cat) != nil {
		return errors.New("model catalog unreadable; refusing to claim the attempt")
	}
	for _, m := range cat.Data {
		if m.ID != model {
			continue
		}
		for _, p := range m.SupportedParameters {
			if p == "tools" {
				return nil
			}
		}
		return errors.New("granted model does not support native tool calling per the provider catalog")
	}
	return errors.New("granted model is not in the provider catalog")
}
