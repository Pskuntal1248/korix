package llmbroker

import (
	"strings"
	"testing"
)

func TestReadKeyLiteral(t *testing.T) {
	for _, text := range []string{"OPENROUTER_API_KEY=sk-test\n", "export OPENROUTER_API_KEY='sk-test'\r\n", "OTHER=$(touch /tmp/no)\nOPENROUTER_API_KEY=\"sk-test\"\n"} {
		got, err := readKey(strings.NewReader(text), "OPENROUTER_API_KEY")
		if err != nil || got != "sk-test" {
			t.Fatalf("literal parse failed: %v", err)
		}
	}
}
func TestReadKeyRejectsUnsafe(t *testing.T) {
	for _, text := range []string{"", "OPENROUTER_API_KEY=", "OPENROUTER_API_KEY=$(echo secret)", "OPENROUTER_API_KEY=`echo secret`", "OPENROUTER_API_KEY=abc\nOPENROUTER_API_KEY=def", "OPENROUTER_API_KEY='unterminated", "OPENROUTER_API_KEY=abc def", "OPENROUTER_API_KEY=abc\\def", "OPENROUTER_API_KEY=abc\x00def"} {
		_, err := readKey(strings.NewReader(text), "OPENROUTER_API_KEY")
		if err == nil {
			t.Fatal("accepted invalid key syntax")
		}
		if strings.Contains(err.Error(), "secret") {
			t.Fatal("error leaked content")
		}
	}
}
