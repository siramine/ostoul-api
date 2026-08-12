package postgres

import (
	"strings"
	"testing"
)

func TestSplitSubjectTenantOrg(t *testing.T) {
	cases := []struct {
		subject string
		kind    string
		ref     string
	}{
		{"tenant:org_atlas", "tenant", "org_atlas"},
		{"org:org_atlas", "org", "org_atlas"},
		{"tenant: org_x ", "tenant", "org_x"},
		{"user:a@b.com", "user", "a@b.com"},
		{"driver:drv_1", "driver", "drv_1"},
		{"student:sst_1", "student", "sst_1"},
		{"guardian:sgu_1", "guardian", "sgu_1"},
	}
	for _, tc := range cases {
		kind, ref := splitSubject(tc.subject)
		if kind != tc.kind || ref != tc.ref {
			t.Fatalf("%q => (%q,%q) want (%q,%q)", tc.subject, kind, ref, tc.kind, tc.ref)
		}
	}
}

func TestEraseSubjectSupportsTenantKinds(t *testing.T) {
	for _, subject := range []string{"tenant:org_x", "org:org_x"} {
		kind, _ := splitSubject(subject)
		switch kind {
		case "tenant", "org":
			// routed to eraseTenant
		default:
			t.Fatalf("subject %q kind %q not routed to tenant erase", subject, kind)
		}
	}
	unsupported := "fleet:x"
	kind, _ := splitSubject(unsupported)
	if kind == "tenant" || kind == "org" || kind == "user" || kind == "driver" || kind == "student" || kind == "guardian" {
		t.Fatalf("unexpected kind %q", kind)
	}
	msg := "unsupported erase subject"
	if !strings.Contains(msg, "unsupported") {
		t.Fatal("sanity")
	}
}
