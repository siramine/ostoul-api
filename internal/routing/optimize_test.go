package routing

import (
	"math"
	"testing"
)

func TestOptimizeOpenPath_CrossedStops(t *testing.T) {
	// Origin O, stops A B C arranged so order O-A-C-B is shorter than O-A-B-C (crossed).
	// Indices: 0=O, 1=A, 2=B, 3=C
	dur := [][]float64{
		{0, 10, 50, 20}, // O→
		{10, 0, 40, 15}, // A→
		{50, 40, 0, 12}, // B→
		{20, 15, 12, 0}, // C→
	}
	dist := [][]float64{
		{0, 100, 500, 200},
		{100, 0, 400, 150},
		{500, 400, 0, 120},
		{200, 150, 120, 0},
	}
	current := []int{0, 1, 2, 3} // O-A-B-C
	curDur := PathCost(dur, current)
	opt := OptimizeOpenPath(dur, dist, true)
	if len(opt.Order) != 4 || opt.Order[0] != 0 {
		t.Fatalf("order %+v", opt.Order)
	}
	if opt.DurationS >= curDur {
		t.Fatalf("want improved duration: current=%v suggested=%v order=%v", curDur, opt.DurationS, opt.Order)
	}
	// Best fixed-start open tour should visit C before B: O-A-C-B
	want := []int{0, 1, 3, 2}
	for i := range want {
		if opt.Order[i] != want[i] {
			t.Fatalf("want order %v, got %v (dur=%v)", want, opt.Order, opt.DurationS)
		}
	}
}

func TestOptimizeOpenPath_AlreadyOptimal(t *testing.T) {
	dur := [][]float64{
		{0, 1, 10},
		{1, 0, 1},
		{10, 1, 0},
	}
	opt := OptimizeOpenPath(dur, nil, true)
	if PathCost(dur, opt.Order) != PathCost(dur, []int{0, 1, 2}) {
		t.Fatalf("order %+v cost %v", opt.Order, opt.DurationS)
	}
}

func TestPathCost_Inf(t *testing.T) {
	m := [][]float64{{0, math.Inf(1)}, {1, 0}}
	if !math.IsInf(PathCost(m, []int{0, 1}), 1) {
		t.Fatal("expected Inf")
	}
}
