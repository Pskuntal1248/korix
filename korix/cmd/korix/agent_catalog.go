package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

// This is schema export, never admission, credential access or execution.
// The exact same native contracts feed provider and MCP clients.
func agentCatalogCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("agent-catalog", flag.ContinueOnError)
	fs.SetOutput(errw)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix agent-catalog scenario.yaml > tools.json (schema export only; no execution or authority)")
		return 2
	}
	s, ok := load(fs.Arg(0), errw)
	if !ok {
		return 3
	}
	if s.Agent == nil {
		fmt.Fprintln(errw, "agent scenario required")
		return 3
	}
	tools, err := llmbroker.MCPTools(s.Agent.Tools)
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	if len(tools) == 0 {
		fmt.Fprintln(errw, "nonempty scoped application tool catalog required")
		return 3
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(tools); err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	return 0
}
