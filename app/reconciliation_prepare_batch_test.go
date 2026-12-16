package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestBuildPrepareGroupBatchesMappingAcrossBoundary(t *testing.T) {
	const totalGroups = reconciliationInsertBatchSize + 2 // 1,002 groups -> 2 group batches (1000 + 2)
	groups := make([]reconciliationReferenceGroup, totalGroups)
	categories := make(map[int64]reconciliationComparables, totalGroups*2+4)
	var nextRowID int64 = 1

	for i := range totalGroups {
		if i == reconciliationInsertBatchSize { // Group 1,001: ambiguous multi-member on both sides
			p1, p2 := nextRowID, nextRowID+1
			c1, c2, c3 := nextRowID+2, nextRowID+3, nextRowID+4
			nextRowID += 5
			groups[i] = reconciliationReferenceGroup{
				Kind:     "ambiguous",
				Payments: []int64{p1, p2},
				CashFlow: []int64{c1, c2, c3},
			}
			continue
		}
		p, c := nextRowID, nextRowID+1
		nextRowID += 2
		groups[i] = reconciliationReferenceGroup{
			Kind:     "candidate",
			Payments: []int64{p},
			CashFlow: []int64{c},
		}
		categories[p] = reconciliationComparables{Category: "ventas"}
		if i == totalGroups-1 { // Group 1,002: differing category to verify payload stays aligned
			categories[c] = reconciliationComparables{Category: "otros"}
		} else {
			categories[c] = reconciliationComparables{Category: "ventas"}
		}
	}

	groupBatches, memberBatches, err := buildPrepareGroupBatches(groups, categories, reconciliationInsertBatchSize)
	if err != nil {
		t.Fatalf("buildPrepareGroupBatches: %v", err)
	}
	if len(groupBatches) != 2 {
		t.Fatalf("group batch count=%d, want 2", len(groupBatches))
	}
	if len(groupBatches[0].ordinals) != reconciliationInsertBatchSize || len(groupBatches[1].ordinals) != 2 {
		t.Fatalf("group batch sizes=%d,%d want %d,2", len(groupBatches[0].ordinals), len(groupBatches[1].ordinals), reconciliationInsertBatchSize)
	}

	// Verify boundary group 1,000, group 1,001, and group 1,002 ordinals and payloads are not reset or swapped.
	if got := groupBatches[0].ordinals[reconciliationInsertBatchSize-1]; got != 1000 {
		t.Fatalf("last ordinal of batch 0=%d, want 1000", got)
	}
	if got := groupBatches[1].ordinals[0]; got != 1001 {
		t.Fatalf("first ordinal of batch 1=%d, want 1001", got)
	}
	if got := groupBatches[1].ordinals[1]; got != 1002 {
		t.Fatalf("second ordinal of batch 1=%d, want 1002", got)
	}
	var payload1001, payload1002 struct {
		Kind          string   `json:"kind"`
		Discrepancies []string `json:"discrepancies"`
	}
	if err := json.Unmarshal([]byte(groupBatches[1].payloads[0]), &payload1001); err != nil {
		t.Fatal(err)
	}
	if payload1001.Kind != "ambiguous" {
		t.Fatalf("group 1001 payload kind=%q, want ambiguous", payload1001.Kind)
	}
	if err := json.Unmarshal([]byte(groupBatches[1].payloads[1]), &payload1002); err != nil {
		t.Fatal(err)
	}
	if payload1002.Kind != "candidate" || !slices.Equal(payload1002.Discrepancies, []string{"category"}) {
		t.Fatalf("group 1002 payload=%+v, want candidate with category discrepancy", payload1002)
	}

	// Flatten member batches and verify exact (groupOrdinal, rowID, ordinal) alignment for group 1,001 and 1,002.
	type memberTriple struct {
		groupOrdinal, rowID, ordinal int64
	}
	var flat []memberTriple
	for _, batch := range memberBatches {
		if len(batch.groupOrdinals) != len(batch.rowIDs) || len(batch.rowIDs) != len(batch.ordinals) {
			t.Fatalf("mismatched member batch lengths: %d %d %d", len(batch.groupOrdinals), len(batch.rowIDs), len(batch.ordinals))
		}
		if len(batch.rowIDs) > reconciliationInsertBatchSize {
			t.Fatalf("member batch exceeded max size: %d", len(batch.rowIDs))
		}
		for i := range batch.rowIDs {
			flat = append(flat, memberTriple{batch.groupOrdinals[i], batch.rowIDs[i], batch.ordinals[i]})
		}
	}
	// First 1,000 candidate groups have 2 members each = 2,000 members; group 1,001 starts at index 2,000.
	g1001 := groups[reconciliationInsertBatchSize]
	want1001 := []memberTriple{
		{1001, g1001.Payments[0], 1},
		{1001, g1001.Payments[1], 2},
		{1001, g1001.CashFlow[0], 1}, // restarts at 1 for cash_flow side
		{1001, g1001.CashFlow[1], 2},
		{1001, g1001.CashFlow[2], 3},
	}
	got1001 := flat[2000:2005]
	if !slices.Equal(got1001, want1001) {
		t.Fatalf("group 1001 member mapping=%+v, want %+v", got1001, want1001)
	}
	g1002 := groups[totalGroups-1]
	want1002 := []memberTriple{
		{1002, g1002.Payments[0], 1},
		{1002, g1002.CashFlow[0], 1},
	}
	got1002 := flat[2005:]
	if !slices.Equal(got1002, want1002) {
		t.Fatalf("group 1002 member mapping=%+v, want %+v", got1002, want1002)
	}
}
