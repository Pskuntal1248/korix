package diagnosis

import "testing"

func TestExactDiagnosisIsSeparateAndMissingNotPass(t *testing.T) {
	expected := Expected{"db", "config-invalid"}
	for _, actual := range []*Submission{nil, {"api", "config-invalid"}, {"db", "crash"}, {"db", "config-invalid"}} {
		v := Evaluate(expected, actual)
		want := actual != nil && actual.Component == expected.Component && actual.Cause == expected.Cause
		if !v.Verified || v.Passed != want || v.Submitted != (actual != nil) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"", "../db", "db;exec", "private data", "UPPER"} {
		if Valid(v, "cause") == nil {
			t.Fatal(v)
		}
	}
}
