package coldchain

// OutOfRange reports whether value breaches min and/or max (nil bound = open).
func OutOfRange(value float64, minV, maxV *float64) bool {
	if minV != nil && value < *minV {
		return true
	}
	if maxV != nil && value > *maxV {
		return true
	}
	return false
}

// MergeObserved expands min/max observed with value.
func MergeObserved(value float64, minObs, maxObs *float64) (minOut, maxOut *float64) {
	minOut, maxOut = minObs, maxObs
	if minOut == nil || value < *minOut {
		v := value
		minOut = &v
	}
	if maxOut == nil || value > *maxOut {
		v := value
		maxOut = &v
	}
	return minOut, maxOut
}

// AlertTypeForChannel maps channel key to alert type.
func AlertTypeForChannel(channelKey string) string {
	switch channelKey {
	case "humidity_pct":
		return "humidity_excursion"
	default:
		return "temp_excursion"
	}
}
