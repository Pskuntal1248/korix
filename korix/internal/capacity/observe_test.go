package capacity

import "testing"

func TestAggregateWindows(t *testing.T) {
	var s []Sample
	add := func(phase string, mb int64, cpu float64) {
		s = append(s, Sample{Service: "app", Phase: phase, WorkingSetBytes: mb << 20, CPUPercent: cpu})
	}
	for i := 0; i < 10; i++ {
		add(PhaseIdle, 100, 5)
	}
	for i := 1; i <= 20; i++ {
		add(PhaseLoad, 100+int64(i)*10, float64(i))
	}
	add("after", 350, 2) // cache growth after the workload still counts for peak
	add(PhaseBuild, 900, 50)
	m := Aggregate("app", s)
	if m.IdleWorkingSetMiB != 100 {
		t.Fatalf("idle %d", m.IdleWorkingSetMiB)
	}
	if m.LoadWorkingSetMiB != 290 { // p95 of 110..300
		t.Fatalf("load %d", m.LoadWorkingSetMiB)
	}
	if m.PeakWorkingSetMiB != 350 {
		t.Fatalf("peak must include post-workload growth: %d", m.PeakWorkingSetMiB)
	}
	if m.CPUP95 != 19 { // p95 over non-build samples only; build CPU excluded by design
		t.Fatalf("cpu %v", m.CPUP95)
	}
	if b := AggregateBuildPeak(s); b != 900 {
		t.Fatalf("build peak %d", b)
	}
}

func TestAggregateMissingWindowsStayUnknown(t *testing.T) {
	m := Aggregate("app", []Sample{{Service: "app", Phase: PhaseLoad, WorkingSetBytes: 200 << 20, CPUPercent: 10}})
	if m.IdleWorkingSetMiB != -1 {
		t.Fatal("missing idle window must stay unknown, not borrow the load number")
	}
	if m.LoadWorkingSetMiB != 200 || m.PeakWorkingSetMiB != 200 {
		t.Fatalf("load/peak %d/%d", m.LoadWorkingSetMiB, m.PeakWorkingSetMiB)
	}
	if b := AggregateBuildPeak(nil); b != -1 {
		t.Fatal("no build samples must stay unknown")
	}
	if m2 := Aggregate("other", []Sample{{Service: "app", Phase: PhaseLoad, WorkingSetBytes: 1 << 20}}); m2.PeakWorkingSetMiB != -1 {
		t.Fatal("samples from another service must not leak")
	}
}
