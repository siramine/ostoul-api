package postgres

import "testing"

func TestCommandResultFailed(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"ok", false},
		{"", false},
		{"SUCCESS", false},
		{"failed to flash", true},
		{"ERROR: denied", true},
		{"timeout waiting", true},
		{"rejected by device", true},
	}
	for _, tc := range cases {
		if got := commandResultFailed(tc.in); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeOtaState(t *testing.T) {
	if normalizeOtaState("updating") != otaStateSent {
		t.Fatal("updating → sent")
	}
	if normalizeOtaState("success") != otaStateSucceeded {
		t.Fatal("success → succeeded")
	}
	if normalizeOtaState("PENDING") != otaStatePending {
		t.Fatal("PENDING → pending")
	}
}
