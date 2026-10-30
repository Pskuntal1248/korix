package dockercli

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/Pskuntal1248/korix/internal/jsonoracle"
)

// AppStateFormat projects only the identity and lifecycle fields needed to say
// that the current run-owned app container is stopped. It never reads
// environment, command, mounts, host paths or any other configuration; only
// the three Korix labels are selected, not the whole label map.
const AppStateFormat = `{"id":{{json .Id}},"image":{{json .Image}},"labels":{"korix.managed":{{json (index .Config.Labels "korix.managed")}},"korix.role":{{json (index .Config.Labels "korix.role")}},"korix.run":{{json (index .Config.Labels "korix.run")}}},"running":{{json .State.Running}},"status":{{json .State.Status}},"exit_code":{{json .State.ExitCode}}}`

const maxAppStateBytes = 8192

var (
	containerIDPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
	exitCodePattern    = regexp.MustCompile(`^(0|[1-9][0-9]{0,2})$`)
	errAppState        = errors.New("app container state unverified")
)

// AppState is the verified lifecycle of one run-owned app container.
type AppState struct {
	ID       string
	Running  bool
	Status   string
	ExitCode int
}

// KnownStopped is true only for an explicit running=false with a terminal
// status. created, restarting, paused, removing and every running state are
// deliberately not stopped: they are transitional or live, not evidence that the
// app exited.
func (s AppState) KnownStopped() bool {
	return !s.Running && (s.Status == "exited" || s.Status == "dead")
}

// InspectRunApp reads the bounded projection for exactly one container and
// accepts it only when it is this run's managed app container running exactly
// the pinned image. Any malformed, ambiguous, oversized or incoherent answer is
// an error; the caller must then treat the state as unknown.
func InspectRunApp(ctx context.Context, read Exec, name, runID, image string) (AppState, error) {
	if read == nil || name == "" || !ValidRunID(runID) || !imageIDPattern.MatchString(image) {
		return AppState{}, errAppState
	}
	out, err := read(ctx, "container", "inspect", "--format", AppStateFormat, name)
	if err != nil || len(out) > maxAppStateBytes {
		return AppState{}, errAppState
	}
	value, err := jsonoracle.Decode(out)
	if err != nil {
		return AppState{}, errAppState
	}
	top, ok := value.(map[string]any)
	if !ok || len(top) != 6 {
		return AppState{}, errAppState
	}
	// Exactly these members, spelled exactly: a case alias or an extra member
	// changes the member count or is absent below.
	id, ok1 := top["id"].(string)
	img, ok2 := top["image"].(string)
	running, ok3 := top["running"].(bool)
	status, ok4 := top["status"].(string)
	code, ok5 := top["exit_code"].(json.Number)
	labels, ok6 := top["labels"].(map[string]any)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) || len(labels) != 3 {
		return AppState{}, errAppState
	}
	managed, m1 := labels["korix.managed"].(string)
	role, m2 := labels["korix.role"].(string)
	run, m3 := labels["korix.run"].(string)
	if !(m1 && m2 && m3) || managed != "true" || role != "app" || run != runID {
		return AppState{}, errAppState
	}
	if !containerIDPattern.MatchString(id) || img != image {
		return AppState{}, errAppState
	}
	if !exitCodePattern.MatchString(string(code)) {
		return AppState{}, errAppState
	}
	n, err := code.Int64()
	if err != nil || n < 0 || n > 255 {
		return AppState{}, errAppState
	}
	switch status {
	case "running", "paused", "restarting":
		if !running {
			return AppState{}, errAppState
		}
	case "created", "exited", "dead", "removing":
		if running {
			return AppState{}, errAppState
		}
	default:
		return AppState{}, errAppState
	}
	return AppState{ID: id, Running: running, Status: status, ExitCode: int(n)}, nil
}
