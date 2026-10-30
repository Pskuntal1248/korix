package llmbroker

import (
	"encoding/json"
	"strings"
)

// safeProviderFailure never returns provider-authored strings. Error bodies can
// contain prompts, credentials and arbitrary instructions. Keep only a fixed
// vocabulary; the HTTP failure still has unknown billing and is never retried.
func safeProviderFailure(raw []byte) string {
	var v struct {
		Error struct {
			Message  string `json:"message"`
			Metadata struct {
				ErrorType string `json:"error_type"`
			} `json:"metadata"`
		} `json:"error"`
	}
	if len(raw) > 65536 || json.Unmarshal(raw, &v) != nil {
		return "unclassified"
	}
	switch v.Error.Metadata.ErrorType {
	case "not_found", "invalid_request", "permission_denied", "rate_limit_exceeded", "insufficient_credits", "provider_error", "server_error", "context_length_exceeded":
		return v.Error.Metadata.ErrorType
	default:
		// Classify known routing failures using fixed output only. This is a
		// provider-reported hint, never proof of cause or a retry instruction.
		message := strings.ToLower(v.Error.Message)
		if strings.HasPrefix(message, "no endpoints found") {
			if strings.Contains(message, "data policy") || strings.Contains(message, "data policies") {
				return "reported_no_endpoints_data_policy"
			}
			if strings.Contains(message, "parameter") {
				return "reported_no_endpoints_parameters"
			}
			if strings.Contains(message, "provider") {
				return "reported_no_endpoints_provider"
			}
			return "reported_no_endpoints"
		}
		return "unclassified"
	}
}
