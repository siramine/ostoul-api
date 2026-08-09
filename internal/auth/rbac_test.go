package auth

import "testing"

func TestHasPermission(t *testing.T) {
	cases := []struct {
		roles []string
		perm  Permission
		want  bool
	}{
		{[]string{RoleViewer}, PermRead, true},
		{[]string{RoleViewer}, PermWrite, false},
		{[]string{RoleViewer}, PermAdmin, false},
		{[]string{RoleDispatcher}, PermWrite, true},
		{[]string{RoleDispatcher}, PermAdmin, false},
		{[]string{"Fleet Manager"}, PermWrite, true},
		{[]string{RoleAdmin}, PermAdmin, true},
		{[]string{RoleDriver}, PermWrite, false},
		{[]string{RoleDriver}, PermDriverWrite, true},
		{[]string{RoleViewer}, PermDriverWrite, false},
		{[]string{RoleDispatcher}, PermDriverWrite, true},
		{[]string{RoleAPIKeyRead}, PermWrite, false},
		{[]string{RoleAPIKeyWrite}, PermWrite, true},
		{[]string{RoleAPIKeyAdmin}, PermAdmin, true},
		{nil, PermRead, false},
	}
	for _, tc := range cases {
		if got := HasPermission(tc.roles, tc.perm); got != tc.want {
			t.Fatalf("roles=%v perm=%v got=%v want=%v", tc.roles, tc.perm, got, tc.want)
		}
	}
}
