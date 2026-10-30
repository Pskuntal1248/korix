package dockercli

import (
	"strings"
	"testing"
)

func okAgent() AgentSpec {
	return AgentSpec{Name: "korix-agent-" + rid, Image: "agent:1", RunID: rid,
		Env: map[string]string{"KORIX_GATEWAY": "http://gw:1", "KORIX_TASK": "fix the app"}, SecretEnv: []string{"KORIX_TOKEN"},
		Command: []string{"python", "agent.py"}}
}

func TestAgentRunArgsShape(t *testing.T) {
	a, err := AgentRunArgs(okAgent())
	if err != nil {
		t.Fatal(err)
	}
	j := " " + strings.Join(a, " ") + " "
	for _, want := range []string{" --network none ", " --read-only ", " --cap-drop ALL ", " --security-opt no-new-privileges ",
		" --user 65534:65534 ", " --pids-limit 128 ", " --memory 512m ", " --memory-swap 512m ", "--tmpfs /work:rw,nosuid,nodev,noexec,size=64m,mode=1777",
		"--label korix.role=agent", " -e KORIX_TOKEN ", " -e KORIX_TASK=fix the app "} {
		if !strings.Contains(j, want) {
			t.Errorf("missing %q in %s", want, j)
		}
	}
	for _, bad := range []string{"--privileged", "--network host", " -v ", "--volume", "--mount", "--device", "docker.sock", " --pid ", "--pid=", " --ipc ", "--cap-add", "KORIX_TOKEN="} {
		if strings.Contains(j, bad) {
			t.Errorf("forbidden %q in %s", bad, j)
		}
	}
	if a[len(a)-3] != "agent:1" {
		t.Errorf("image/command misplaced: %v", a)
	}
}

func TestAgentRunArgsRejects(t *testing.T) {
	cases := map[string]func(*AgentSpec){
		"no name":         func(s *AgentSpec) { s.Name = "" },
		"bad run id":      func(s *AgentSpec) { s.RunID = "x" },
		"flag image":      func(s *AgentSpec) { s.Image = "--privileged" },
		"host net":        func(s *AgentSpec) { s.Network = "host" },
		"bridge net":      func(s *AgentSpec) { s.Network = "Bridge" },
		"container net":   func(s *AgentSpec) { s.Network = "container:abc" },
		"flag net":        func(s *AgentSpec) { s.Network = "--x" },
		"root user":       func(s *AgentSpec) { s.User = "0" },
		"root group form": func(s *AgentSpec) { s.User = "0:0" },
		"named user":      func(s *AgentSpec) { s.User = "root" },
		"secret in env":   func(s *AgentSpec) { s.Env["KORIX_TOKEN"] = "abc"; s.SecretEnv = nil },
		"dup env":         func(s *AgentSpec) { s.Env["X_Y"] = "1"; s.SecretEnv = []string{"X_Y"} },
		"bad env name":    func(s *AgentSpec) { s.Env["bad-name"] = "1" },
		"bad cpus":        func(s *AgentSpec) { s.CPUs = "1; rm" },
	}
	for name, mod := range cases {
		s := okAgent()
		mod(&s)
		if _, err := AgentRunArgs(s); err == nil {
			t.Errorf("%s: must be rejected", name)
		}
	}
}

func TestAgentNamedNetworkAllowed(t *testing.T) {
	s := okAgent()
	s.Network = "korix-agentnet-" + rid
	a, err := AgentRunArgs(s)
	if err != nil || !strings.Contains(strings.Join(a, " "), "--network korix-agentnet-"+rid) {
		t.Fatalf("%v %v", a, err)
	}
}

func TestAgentReplyCapMetadataNotCredentials(t *testing.T) {
	s := okAgent()
	s.Env["KORIX_MODEL_MAX_TOKENS"] = "1024"
	args, err := AgentRunArgs(s)
	if err != nil || !strings.Contains(strings.Join(args, " "), "-e KORIX_MODEL_MAX_TOKENS=1024") {
		t.Fatal(args, err)
	}
	for _, value := range []string{"", "0", "65537", "true", "secret", "01", "+1"} {
		s.Env["KORIX_MODEL_MAX_TOKENS"] = value
		if _, err := AgentRunArgs(s); err == nil {
			t.Fatal("accepted", value)
		}
	}
	delete(s.Env, "KORIX_MODEL_MAX_TOKENS")
	for _, name := range []string{"KORIX_MODEL_TOKEN", "KORIX_MODEL_MAX_TOKENS_SECRET", "KORIX_MODEL_API_KEY"} {
		s.Env[name] = "1024"
		if _, err := AgentRunArgs(s); err == nil {
			t.Fatal("credential exception widened", name)
		}
		delete(s.Env, name)
	}
}
