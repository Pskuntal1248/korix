package jsonoracle

import (
	"strings"
	"testing"
)

func TestExactSemanticsAndStrictness(t *testing.T) {
	for _, pair := range [][2]string{{`{"a":1,"b":[true,null,"x"]}`, `{"b":[true,null,"x"],"a":1.0}`}, {`9007199254740993`, `9007199254740993`}, {`1e3`, `1000`}} {
		if e := Exact(pair[0], pair[1]); e != nil {
			t.Fatal(pair, e)
		}
	}
	for _, pair := range [][2]string{{`9007199254740993`, `9007199254740992`}, {`[1,2]`, `[2,1]`}, {`{"a":1}`, `{"a":1,"b":2}`}, {`1`, `"1"`}, {`null`, `false`}, {`1`, `1 2`}, {`{"a":1}`, `{"a":1,"a":1}`}} {
		if e := Exact(pair[0], pair[1]); e == nil {
			t.Fatal(pair)
		}
	}
	for _, bad := range []string{`{"a":1,"a":2}`, strings.Repeat("[", 34) + "0" + strings.Repeat("]", 34), strings.Repeat(" ", MaxBytes) + "1", `[1,]`, `NaN`, `1e1000000000`, strings.Repeat("9", 257)} {
		if IsValid(bad) {
			t.Fatal("invalid accepted")
		}
	}
}
func TestRecordsStableIdentityContentAndAdditionalWork(t *testing.T) {
	expected := `[{"id":1,"value":"first"},{"id":2,"value":"second"}]`
	keys := []string{"id"}
	for _, actual := range []string{`[{"id":2,"value":"second"},{"id":1.0,"value":"first"}]`, `[{"id":1,"value":"first"},{"id":2,"value":"second"},{"id":3,"value":"new work"}]`} {
		if e := Records(expected, actual, keys, true); e != nil {
			t.Fatal(actual, e)
		}
	}
	for _, actual := range []string{`[{"id":1,"value":"first"}]`, `[{"id":1,"value":"first"},{"id":2,"value":"changed"}]`, `[{"id":1,"value":"first"},{"id":1.0,"value":"first"},{"id":2,"value":"second"}]`, `[{"id":"1","value":"first"},{"id":2,"value":"second"}]`, `[{"id":1,"value":"first","extra":1},{"id":2,"value":"second"}]`} {
		if e := Records(expected, actual, keys, true); e == nil {
			t.Fatal(actual)
		}
	}
	if e := Records(expected, expected[:len(expected)-1]+`,{"id":3,"value":"new"}]`, keys, false); e == nil {
		t.Fatal("unexpected additional record")
	}
	for _, k := range [][]string{nil, {"id", "id"}, {"missing"}} {
		if e := Records(expected, expected, k, true); e == nil {
			t.Fatal(k)
		}
	}
}
func TestRecordsRejectDuplicateUnexpectedIdentities(t *testing.T) {
	if e := Records(`[{"id":1}]`, `[{"id":1},{"id":2},{"id":2}]`, []string{"id"}, true); e == nil {
		t.Fatal("duplicate extras allowed")
	}
}
