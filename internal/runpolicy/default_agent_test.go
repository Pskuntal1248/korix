package runpolicy

import "testing"

func TestStratusIntendedDefaultDoesNotEnableExecutionOrModelChoice(t *testing.T) {
	choice, e := ResolveAgent("")
	if e != nil || choice.ID != "stratus" || !choice.IntendedDefault || !choice.IntegrationComplete || !choice.RunSelectable || !choice.ModelProviderSeparate {
		t.Fatal(choice, e)
	}
	alternative, e := ResolveAgent("claudecode")
	if e != nil || alternative.ID != "claudecode" || alternative.IntendedDefault || !alternative.RunSelectable {
		t.Fatal(alternative, e)
	}
	if _, e := ResolveAgent("unknown"); e == nil {
		t.Fatal("silent fallback")
	}
}
