package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// A live positive baseline must carry fresh evidence and explicit operator
// policy. Merely selecting the dockerlive build tag grants neither.
func liveBootstrapCapacityOptions(getenv func(string) string) ([]string, error) {
	evidence := getenv("KORIX_LIVE_CAPACITY_EVIDENCE")
	image := getenv("KORIX_LIVE_CAPACITY_PROBE_IMAGE_ID")
	confirm := getenv("KORIX_LIVE_CONFIRM_CAPACITY_READONLY_HELPER")
	if getenv("KORIX_LIVE_EXCLUSIVE_EXPERIMENT") != "1" || getenv("KORIX_LIVE_ACCEPT_BUILD_RESOURCE_LIMITS") != "1" {
		return nil, fmt.Errorf("positive live bootstrap requires explicit exclusive experiment and accepted uncapped build/disk risks")
	}
	flags := []string{"--exclusive-experiment", "--accept-build-resource-limits"}
	switch {
	case evidence != "" && image == "" && confirm == "":
		return append(flags, "--capacity-evidence", evidence), nil
	case evidence == "" && regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(image) && confirm == "1":
		return append(flags, "--capacity-probe-image-id", image, "--confirm-capacity-readonly-helper"), nil
	default:
		return nil, fmt.Errorf("positive live bootstrap requires fresh capacity evidence OR an immutable already-local image plus explicit readonly daemon-root helper consent; not both")
	}
}

func TestLiveBootstrapCapacityOptionsFailClosed(t *testing.T) {
	valid := map[string]string{"KORIX_LIVE_EXCLUSIVE_EXPERIMENT": "1", "KORIX_LIVE_ACCEPT_BUILD_RESOURCE_LIMITS": "1", "KORIX_LIVE_CAPACITY_EVIDENCE": "/private/fresh-observation.json"}
	get := func(k string) string { return valid[k] }
	flags, err := liveBootstrapCapacityOptions(get)
	if err != nil || !strings.Contains(strings.Join(flags, " "), "--capacity-evidence /private/fresh-observation.json") {
		t.Fatalf("evidence path: %v %v", flags, err)
	}
	delete(valid, "KORIX_LIVE_CAPACITY_EVIDENCE")
	valid["KORIX_LIVE_CAPACITY_PROBE_IMAGE_ID"] = "sha256:" + strings.Repeat("a", 64)
	valid["KORIX_LIVE_CONFIRM_CAPACITY_READONLY_HELPER"] = "1"
	flags, err = liveBootstrapCapacityOptions(get)
	if err != nil || !strings.Contains(strings.Join(flags, " "), "--confirm-capacity-readonly-helper") {
		t.Fatalf("probe path: %v %v", flags, err)
	}
	for _, key := range []string{"KORIX_LIVE_EXCLUSIVE_EXPERIMENT", "KORIX_LIVE_ACCEPT_BUILD_RESOURCE_LIMITS", "KORIX_LIVE_CAPACITY_PROBE_IMAGE_ID", "KORIX_LIVE_CONFIRM_CAPACITY_READONLY_HELPER"} {
		prior := valid[key]
		delete(valid, key)
		if _, err = liveBootstrapCapacityOptions(get); err == nil {
			t.Fatalf("missing %s must fail", key)
		}
		valid[key] = prior
	}
	valid["KORIX_LIVE_CAPACITY_EVIDENCE"] = "/private/fresh-observation.json"
	if _, err = liveBootstrapCapacityOptions(get); err == nil {
		t.Fatal("mixed evidence/probe refused")
	}
}
