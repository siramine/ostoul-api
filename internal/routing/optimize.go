package routing

import (
	"math"
)

// MaxOptimizeStops is the hard cap for single-job stop optimize (R5 / D11).
const MaxOptimizeStops = 12

// OptimizeResult is a shorter open path through matrix nodes.
type OptimizeResult struct {
	// Order is node indices into the matrix (includes fixed start at Order[0] when FixedStart).
	Order []int
	// DurationS / DistanceM are tour aggregates for Order.
	DurationS float64
	DistanceM float64
}

// OptimizeOpenPath finds a low-cost open tour on a complete duration/distance matrix.
//
// When fixedStart is true, node 0 stays first and only nodes 1..n-1 are reordered
// (vehicle/origin → stops). When false, any start is allowed (stop-only tour).
//
// Uses Held–Karp DP (exact) for n ≤ MaxOptimizeStops+1 matrix size. Callers must
// enforce the stop cap before building the matrix.
func OptimizeOpenPath(durations, distances [][]float64, fixedStart bool) OptimizeResult {
	n := len(durations)
	if n == 0 {
		return OptimizeResult{}
	}
	if n == 1 {
		return OptimizeResult{Order: []int{0}, DurationS: 0, DistanceM: 0}
	}
	if distances == nil || len(distances) != n {
		distances = zeroMatrix(n)
	}

	if fixedStart {
		order, dS, dM := heldKarpFixedStart(durations, distances)
		return OptimizeResult{Order: order, DurationS: dS, DistanceM: dM}
	}
	best := OptimizeResult{DurationS: math.Inf(1), DistanceM: math.Inf(1)}
	for start := 0; start < n; start++ {
		// Remap so start becomes index 0 for fixed-start DP.
		mapFwd := make([]int, n)
		mapFwd[0] = start
		k := 1
		for i := 0; i < n; i++ {
			if i == start {
				continue
			}
			mapFwd[k] = i
			k++
		}
		dRem := remapMatrix(durations, mapFwd)
		xRem := remapMatrix(distances, mapFwd)
		orderRem, dS, dM := heldKarpFixedStart(dRem, xRem)
		if dS < best.DurationS {
			order := make([]int, len(orderRem))
			for i, idx := range orderRem {
				order[i] = mapFwd[idx]
			}
			best = OptimizeResult{Order: order, DurationS: dS, DistanceM: dM}
		}
	}
	return best
}

// PathCost sums matrix[order[i]][order[i+1]] along order.
func PathCost(matrix [][]float64, order []int) float64 {
	if len(order) < 2 {
		return 0
	}
	var sum float64
	for i := 0; i < len(order)-1; i++ {
		a, b := order[i], order[i+1]
		if a < 0 || b < 0 || a >= len(matrix) || b >= len(matrix[a]) {
			return math.Inf(1)
		}
		v := matrix[a][b]
		if math.IsInf(v, 1) || math.IsNaN(v) {
			return math.Inf(1)
		}
		sum += v
	}
	return sum
}

func heldKarpFixedStart(dur, dist [][]float64) (order []int, durationS, distanceM float64) {
	n := len(dur)
	full := 1<<n - 1
	const inf = math.MaxFloat64 / 4

	// dp[mask][j] = min duration to visit mask ending at j (0 always in mask).
	dp := make([][]float64, 1<<n)
	parent := make([][]int, 1<<n)
	for m := 0; m <= full; m++ {
		dp[m] = make([]float64, n)
		parent[m] = make([]int, n)
		for j := 0; j < n; j++ {
			dp[m][j] = inf
			parent[m][j] = -1
		}
	}
	dp[1][0] = 0

	for mask := 1; mask <= full; mask++ {
		if mask&1 == 0 {
			continue
		}
		for j := 0; j < n; j++ {
			if mask&(1<<j) == 0 || dp[mask][j] >= inf {
				continue
			}
			for k := 1; k < n; k++ {
				if mask&(1<<k) != 0 {
					continue
				}
				cost := dur[j][k]
				if math.IsInf(cost, 1) || math.IsNaN(cost) {
					continue
				}
				next := mask | (1 << k)
				cand := dp[mask][j] + cost
				if cand < dp[next][k] {
					dp[next][k] = cand
					parent[next][k] = j
				}
			}
		}
	}

	end := -1
	best := inf
	for j := 0; j < n; j++ {
		if dp[full][j] < best {
			best = dp[full][j]
			end = j
		}
	}
	if end < 0 {
		// Fallback: identity order.
		order = make([]int, n)
		for i := range order {
			order[i] = i
		}
		return order, PathCost(dur, order), PathCost(dist, order)
	}

	// Reconstruct path end → start, then reverse.
	rev := make([]int, 0, n)
	mask := full
	cur := end
	for cur >= 0 {
		rev = append(rev, cur)
		p := parent[mask][cur]
		if p < 0 {
			break
		}
		mask ^= 1 << cur
		cur = p
	}
	order = make([]int, len(rev))
	for i := range rev {
		order[i] = rev[len(rev)-1-i]
	}
	durationS = PathCost(dur, order)
	distanceM = PathCost(dist, order)
	return order, durationS, distanceM
}

func remapMatrix(m [][]float64, mapFwd []int) [][]float64 {
	n := len(mapFwd)
	out := make([][]float64, n)
	for i := 0; i < n; i++ {
		out[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			out[i][j] = m[mapFwd[i]][mapFwd[j]]
		}
	}
	return out
}

func zeroMatrix(n int) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
	}
	return m
}
