package experiment

import (
	"context"
	"strings"
	"testing"
)

type resetTopologyReader map[string]string

func (r resetTopologyReader) ReadResetTopology(context.Context) (map[string]string, error) {
	return r, nil
}
func TestTopologyDeclarationCannotPassPartialVerifier(t *testing.T) {
	contract, _ := resetFixture(t)
	reader := resetTopologyReader{"app": strings.Repeat("b", 64)}
	if contract.VerifyBackendTopology(context.Background(), reader) == nil {
		t.Fatal("implicit topology contract accepted")
	}
	old, _ := contract.Digest()
	contract.Topology = reader
	current, _ := contract.Digest()
	if old == current {
		t.Fatal("topology missing immutable binding")
	}
	if contract.VerifyRuntime(contract.Images, contract.Data) == nil || contract.VerifyRuntimeWithConfiguration(contract.Images, contract.Data, nil) == nil || contract.VerifyRuntimeComplete(contract.Images, contract.Data, nil, nil) == nil {
		t.Fatal("partial verification accepted topology contract")
	}
	if err := contract.VerifyRuntimeComplete(contract.Images, contract.Data, nil, reader); err != nil {
		t.Fatal(err)
	}
	if err := contract.VerifyBackendTopology(context.Background(), reader); err != nil {
		t.Fatal(err)
	}
	if contract.VerifyBackendTopology(context.Background(), resetTopologyReader{"app": strings.Repeat("c", 64)}) == nil {
		t.Fatal("topology drift accepted")
	}
}
