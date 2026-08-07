package bootstrap_test

import (
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"golang.org/x/crypto/bcrypt"
)

func TestValidateRequiresStrongPassword(t *testing.T) {
	err := bootstrap.Validate(bootstrap.Options{
		TenantName: "Pilot",
		Email:      "admin@example.com",
		Name:       "Admin",
		Password:   "short",
	})
	if err == nil || !strings.Contains(err.Error(), "12") {
		t.Fatalf("expected length error, got %v", err)
	}
}

func TestValidateRejectsSeedPassword(t *testing.T) {
	err := bootstrap.Validate(bootstrap.Options{
		TenantName: "Pilot",
		Email:      "admin@example.com",
		Name:       "Admin",
		Password:   "password",
	})
	if err == nil || !strings.Contains(err.Error(), "never allowed") {
		t.Fatalf("expected seed password rejection, got %v", err)
	}
}

func TestValidateRequiresEmailAndName(t *testing.T) {
	base := bootstrap.Options{
		TenantName: "Pilot",
		Email:      "admin@example.com",
		Name:       "Admin",
		Password:   "a-very-long-secret",
	}
	bad := base
	bad.Email = ""
	if err := bootstrap.Validate(bad); err == nil {
		t.Fatal("expected email required")
	}
	bad = base
	bad.Name = ""
	if err := bootstrap.Validate(bad); err == nil {
		t.Fatal("expected name required")
	}
	bad = base
	bad.TenantName = ""
	bad.TenantID = ""
	if err := bootstrap.Validate(bad); err == nil {
		t.Fatal("expected tenant required")
	}
}

func TestValidatePlan(t *testing.T) {
	err := bootstrap.Validate(bootstrap.Options{
		TenantName: "Pilot",
		Email:      "admin@example.com",
		Name:       "Admin",
		Password:   "a-very-long-secret",
		Plan:       "platinum",
	})
	if err == nil {
		t.Fatal("expected invalid plan")
	}
}

func TestDevPasswordHashMatchesPassword(t *testing.T) {
	if err := bcrypt.CompareHashAndPassword([]byte(bootstrap.DevPasswordHash), []byte("password")); err != nil {
		t.Fatalf("DevPasswordHash must verify password: %v", err)
	}
}

func TestSeedUserIDsStable(t *testing.T) {
	want := map[string]bool{
		"user_dispatcher": true,
		"user_viewer":     true,
		"user_admin":      true,
	}
	if len(bootstrap.SeedUserIDs) != len(want) {
		t.Fatalf("seed ids %+v", bootstrap.SeedUserIDs)
	}
	for _, id := range bootstrap.SeedUserIDs {
		if !want[id] {
			t.Fatalf("unexpected seed id %s", id)
		}
	}
}
