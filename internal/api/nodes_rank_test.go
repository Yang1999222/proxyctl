package api

import "testing"

func TestSortRankRows(t *testing.T) {
	rows := []rankRow{
		{NodeID: "b", OK: true, DelayMS: 50},
		{NodeID: "a", OK: false, Error: "x"},
		{NodeID: "c", OK: true, DelayMS: 10},
	}
	sortRankRows(rows)
	if !rows[0].OK || rows[0].DelayMS != 10 || !rows[1].OK || rows[1].DelayMS != 50 || rows[2].OK {
		t.Fatalf("order=%+v", rows)
	}
}