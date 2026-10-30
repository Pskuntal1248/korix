package experiment

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type resetConfigReader struct {
	values map[string]string
	err    error
}

func (r resetConfigReader) ReadResetConfiguration(context.Context) (map[string]string, error) {
	return r.values, r.err
}
func TestIndependentResetConfigurationVerification(t *testing.T) {
	contract, _ := resetFixture(t)
	reader := resetConfigReader{values: map[string]string{"app": strings.Repeat("b", 64)}}
	if contract.VerifyBackendConfiguration(context.Background(), reader) == nil {
		t.Fatal("undeclared baseline captured implicitly")
	}
	old, _ := contract.Digest()
	contract.Configuration = reader.values
	newDigest, _ := contract.Digest()
	if old == newDigest {
		t.Fatal("configuration omitted from private reset binding")
	}
	if contract.VerifyRuntime(contract.Images, contract.Data) == nil {
		t.Fatal("legacy partial verifier accepted configuration declaration")
	}
	if contract.VerifyRuntimeWithConfiguration(contract.Images, contract.Data, nil) == nil {
		t.Fatal("complete verifier accepted missing configuration")
	}
	if e := contract.VerifyRuntimeWithConfiguration(contract.Images, contract.Data, reader.values); e != nil {
		t.Fatal(e)
	}
	if e := contract.VerifyBackendConfiguration(context.Background(), reader); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []resetConfigReader{{}, {values: map[string]string{"app": strings.Repeat("c", 64)}}, {values: map[string]string{"app": reader.values["app"], "extra": reader.values["app"]}}, {err: errors.New("unavailable")}} {
		if contract.VerifyBackendConfiguration(context.Background(), bad) == nil {
			t.Fatal("unverifiable configuration accepted")
		}
	}
	contract.Configuration = map[string]string{"app": "mutable"}
	if contract.Validate() == nil {
		t.Fatal("non-digest configuration accepted")
	}
}
