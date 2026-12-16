package main

import "testing"

func TestReconciliationCSVOutletsUseOnlyScopedRun(t *testing.T) {
	config := reconciliationPreviewConfig{outlets: map[string]int64{"Centro": 2, "Sur": 3}}
	if err := validateReconciliationCSVOutlets([]int64{3, 2}, config); err != nil {
		t.Fatal(err)
	}
	if err := validateReconciliationCSVOutlets([]int64{2}, config); err == nil {
		t.Fatal("accepted an outlet outside the run")
	}
}
