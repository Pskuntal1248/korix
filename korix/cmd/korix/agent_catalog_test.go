package main

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentCatalogExportIsEffectFreeAndUsesNativeSchemas(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "s.yaml")
	if err := os.WriteFile(path, []byte(agentYAML), 0600); err != nil {
		t.Fatal(err)
	}
	// Referenced build dirs do not exist. Export does not build, admit, read
	// model keys or contact Docker; it validates the scenario declaration only.
	code, out, errs := do("agent-catalog", path)
	if code != 0 {
		t.Fatal(code, errs)
	}
	var tools []llmbroker.MCPTool
	if err := json.Unmarshal([]byte(out), &tools); err != nil {
		t.Fatal(err)
	}
	if len(tools) != 3 || tools[0].Name != "get_env" || tools[1].Name != "set_env" || tools[2].Name != "submit" {
		t.Fatal(out)
	}
	for _, tool := range tools {
		if tool.Name == "llm" {
			t.Fatal("model transport exposed")
		}
	}
	if strings.Contains(out, "APP_MODE") || strings.Contains(out, "broken") {
		t.Fatal("scenario values leaked", out)
	}
	if code, _, _ := do("agent-catalog"); code != 2 {
		t.Fatal(code)
	}
	if code, _, _ := do("agent-catalog", "--help"); code != 0 {
		t.Fatal(code)
	}
	if code, _, _ := do("agent-catalog", "/missing"); code != 3 {
		t.Fatal(code)
	}
}
