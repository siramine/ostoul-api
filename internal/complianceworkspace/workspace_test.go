package complianceworkspace

import "testing"

func TestExpiryStatus(t *testing.T) {
	today := "2026-08-20"
	soon := "2026-09-19"
	cases := []struct {
		expiry string
		want   string
	}{
		{"", ""},
		{"2026-08-19", StatusExpired},
		{"2026-08-20", StatusExpiringSoon},
		{"2026-09-19", StatusExpiringSoon},
		{"2026-09-20", "valid"},
	}
	for _, c := range cases {
		if got := ExpiryStatus(c.expiry, today, soon); got != c.want {
			t.Fatalf("ExpiryStatus(%q)=%q want %q", c.expiry, got, c.want)
		}
	}
}

func TestCompletenessScore(t *testing.T) {
	c := CompletenessScore(true, false, 2, 1, 0)
	if c.Score != 100 {
		t.Fatalf("score=%d want 100", c.Score)
	}
	c = CompletenessScore(false, true, 0, 0, 1)
	if c.Score != 0 || c.OpenIncidents != 1 {
		t.Fatalf("empty score=%d open=%d", c.Score, c.OpenIncidents)
	}
}
