package coldchain_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/coldchain"
)

func TestOutOfRange(t *testing.T) {
	minV, maxV := 0.0, 8.0
	if !coldchain.OutOfRange(-1, &minV, &maxV) {
		t.Fatal("below min")
	}
	if !coldchain.OutOfRange(9, &minV, &maxV) {
		t.Fatal("above max")
	}
	if coldchain.OutOfRange(4, &minV, &maxV) {
		t.Fatal("in range")
	}
	if !coldchain.OutOfRange(10, nil, &maxV) {
		t.Fatal("max only")
	}
}

func TestMergeObserved(t *testing.T) {
	minO, maxO := coldchain.MergeObserved(5, nil, nil)
	if minO == nil || maxO == nil || *minO != 5 || *maxO != 5 {
		t.Fatalf("%v %v", minO, maxO)
	}
	minO, maxO = coldchain.MergeObserved(3, minO, maxO)
	if *minO != 3 || *maxO != 5 {
		t.Fatalf("%v %v", *minO, *maxO)
	}
}
