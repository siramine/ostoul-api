package platformcontrol

import "testing"

func TestHasPermission(t *testing.T) {
	cases := []struct {
		roles []string
		perm  Permission
		want  bool
	}{
		{[]string{RoleOwner}, PermOperators, true},
		{[]string{RoleOwner}, PermOps, true},
		{[]string{RoleBilling}, PermBilling, true},
		{[]string{RoleBilling}, PermWrite, true},
		{[]string{RoleBilling}, PermOps, false},
		{[]string{RoleSupport}, PermRead, true},
		{[]string{RoleSupport}, PermBilling, false},
		{[]string{RoleOps}, PermOps, true},
		{[]string{RoleOps}, PermWrite, false},
		{[]string{RoleSupport}, PermAudit, true},
		{nil, PermRead, false},
	}
	for _, tc := range cases {
		if got := HasPermission(tc.roles, tc.perm); got != tc.want {
			t.Fatalf("roles=%v perm=%v got=%v want=%v", tc.roles, tc.perm, got, tc.want)
		}
	}
}

func TestValidRole(t *testing.T) {
	if !ValidRole("platform_owner") {
		t.Fatal("expected platform_owner alias")
	}
	if ValidRole("Admin") {
		t.Fatal("tenant Admin must not be a platform role")
	}
}
