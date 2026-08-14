package telemetry

import (
	"math"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// FloatSample is one extracted channel reading for series bucketing (O13 CC0).
type FloatSample struct {
	At    time.Time
	Value float64
}

// SeriesPoint is one time-bucket aggregate.
type SeriesPoint struct {
	T       time.Time `json:"t"`
	Avg     float64   `json:"avg"`
	Min     float64   `json:"min"`
	Max     float64   `json:"max"`
	Samples int       `json:"samples"`
}

// DoorSample is one door open/closed reading for interval merge (O13 CC2).
type DoorSample struct {
	At   time.Time
	Open bool
}

// DoorInterval is a contiguous door-open window.
type DoorInterval struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// MergeDoorIntervals collapses ordered door samples into open windows.
// A gap longer than maxGap closes the current open interval at the last open sample.
func MergeDoorIntervals(samples []DoorSample, maxGap time.Duration) []DoorInterval {
	if maxGap <= 0 {
		maxGap = 15 * time.Minute
	}
	var out []DoorInterval
	var openFrom *time.Time
	var lastOpen time.Time
	for _, s := range samples {
		at := s.At.UTC()
		if s.Open {
			if openFrom == nil {
				t := at
				openFrom = &t
				lastOpen = at
				continue
			}
			if at.Sub(lastOpen) > maxGap {
				out = append(out, DoorInterval{From: *openFrom, To: lastOpen})
				t := at
				openFrom = &t
			}
			lastOpen = at
			continue
		}
		if openFrom != nil {
			to := lastOpen
			if !at.Before(lastOpen) {
				to = at
			}
			out = append(out, DoorInterval{From: *openFrom, To: to})
			openFrom = nil
		}
	}
	if openFrom != nil {
		out = append(out, DoorInterval{From: *openFrom, To: lastOpen})
	}
	return out
}

// ParseBucketDuration maps 5m|15m|1h (default 15m when empty).
func ParseBucketDuration(bucket string) (time.Duration, string, error) {
	switch bucket {
	case "", "15m":
		return 15 * time.Minute, "15m", nil
	case "5m":
		return 5 * time.Minute, "5m", nil
	case "1h":
		return time.Hour, "1h", nil
	default:
		return 0, "", apperr.Validation("invalid bucket", apperr.FieldIssue{Field: "bucket", Issue: "must be 5m, 15m, or 1h"})
	}
}

// BucketFloatSamples aggregates samples into fixed UTC buckets (order preserved by first-seen bucket).
func BucketFloatSamples(samples []FloatSample, bucketDur time.Duration) []SeriesPoint {
	if bucketDur <= 0 || len(samples) == 0 {
		return nil
	}
	sec := int64(bucketDur.Seconds())
	if sec <= 0 {
		return nil
	}
	type agg struct {
		sum     float64
		min     float64
		max     float64
		samples int
		start   time.Time
	}
	buckets := map[int64]*agg{}
	var order []int64
	for _, s := range samples {
		at := s.At.UTC()
		key := at.Unix() / sec
		b := buckets[key]
		if b == nil {
			b = &agg{min: s.Value, max: s.Value, start: time.Unix(key*sec, 0).UTC()}
			buckets[key] = b
			order = append(order, key)
		}
		b.sum += s.Value
		b.samples++
		if s.Value < b.min {
			b.min = s.Value
		}
		if s.Value > b.max {
			b.max = s.Value
		}
	}
	out := make([]SeriesPoint, 0, len(order))
	for _, key := range order {
		b := buckets[key]
		out = append(out, SeriesPoint{
			T:       b.start,
			Avg:     math.Round((b.sum/float64(b.samples))*10) / 10,
			Min:     b.min,
			Max:     b.max,
			Samples: b.samples,
		})
	}
	return out
}
