package bootstrap_test

import (
	"strings"
	"testing"
	"time"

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

func TestValidateInviteOnlySkipsPassword(t *testing.T) {
	err := bootstrap.Validate(bootstrap.Options{
		TenantName: "Pilot",
		Email:      "admin@example.com",
		Name:       "Admin",
		InviteOnly: true,
	})
	if err != nil {
		t.Fatalf("invite-only should skip password: %v", err)
	}
}

func TestValidateInviteOnlyRejectsPassword(t *testing.T) {
	err := bootstrap.Validate(bootstrap.Options{
		TenantName: "Pilot",
		Email:      "admin@example.com",
		Name:       "Admin",
		InviteOnly: true,
		Password:   "a-very-long-secret",
	})
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("expected empty password when inviteOnly, got %v", err)
	}
}

func TestValidateLocaleTimezoneTrial(t *testing.T) {
	base := bootstrap.Options{
		TenantName: "Pilot",
		Email:      "admin@example.com",
		Name:       "Admin",
		InviteOnly: true,
	}
	bad := base
	bad.DefaultLocale = "de"
	if err := bootstrap.Validate(bad); err == nil {
		t.Fatal("expected locale error")
	}
	bad = base
	bad.Timezone = "Not/AZone"
	if err := bootstrap.Validate(bad); err == nil {
		t.Fatal("expected timezone error")
	}
	bad = base
	bad.SubscriptionStatus = "trialing"
	if err := bootstrap.Validate(bad); err == nil {
		t.Fatal("expected trialEndsAt required")
	}
	future := time.Now().UTC().Add(48 * time.Hour)
	ok := base
	ok.DefaultLocale = "fr"
	ok.Timezone = "Africa/Casablanca"
	ok.CountryCode = "MA"
	ok.Currency = "MAD"
	ok.SubscriptionStatus = "trialing"
	ok.TrialEndsAt = &future
	if err := bootstrap.Validate(ok); err != nil {
		t.Fatalf("expected valid options: %v", err)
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
