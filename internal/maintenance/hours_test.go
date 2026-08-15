package maintenance

import "testing"

func TestAdvanceNextDueHours(t *testing.T) {
	cases := []struct {
		name     string
		due      float64
		interval float64
		hours    float64
		want     float64
	}{
		{"on time", 250, 250, 250, 500},
		{"slightly late", 250, 250, 251, 500},
		{"very late still one cycle", 250, 250, 600, 850},
		{"zero due uses hours", 0, 100, 55, 155},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AdvanceNextDueHours(tc.due, tc.interval, tc.hours)
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
