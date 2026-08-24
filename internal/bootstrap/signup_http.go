package bootstrap

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// SignupResult is returned by HTTPSignup for the public API.
type SignupResult struct {
	TenantID                  string
	UserID                    string
	Email                     string
	RequiresEmailVerification bool
}

// SignupRequest is the public signup input (includes Terms acceptance).
type SignupRequest struct {
	TenantName  string
	Email       string
	Name        string
	Password    string
	AcceptTerms bool
	ClientIP    string
	UserAgent   string
}

// SignupDeps wires optional post-create email verification.
type SignupDeps struct {
	Pool                *pgxpool.Pool
	Identity            *auth.IdentityService
	RequireVerification bool // when true (SMTP configured), leave email unverified and send mail
}

// HTTPSignup adapts PublicSignup for the public auth API (maps errors to apperr).
func HTTPSignup(deps SignupDeps) func(ctx context.Context, req SignupRequest) (SignupResult, error) {
	return func(ctx context.Context, req SignupRequest) (SignupResult, error) {
		if !req.AcceptTerms {
			return SignupResult{}, apperr.Validation(
				"terms and privacy acceptance is required",
				apperr.FieldIssue{Field: "acceptTerms", Issue: "required"},
			)
		}
		opts := Options{
			TenantName:        req.TenantName,
			Email:             req.Email,
			Name:              req.Name,
			Password:          req.Password,
			Plan:              "starter",
			SkipEmailVerified: deps.RequireVerification,
			RecordConsent:     true,
			ClientIP:          req.ClientIP,
			UserAgent:         req.UserAgent,
		}
		res, err := PublicSignup(ctx, deps.Pool, opts)
		if err != nil {
			return SignupResult{}, MapSignupError(err)
		}
		out := SignupResult{
			TenantID:                  res.TenantID,
			UserID:                    res.UserID,
			Email:                     res.Email,
			RequiresEmailVerification: deps.RequireVerification,
		}
		if deps.RequireVerification && deps.Identity != nil {
			if err := deps.Identity.IssueEmailVerification(ctx, res.UserID, res.Email); err != nil {
				// Account exists; surface mail failure so the client can resend.
				return out, apperr.Unavailable("account created but verification email failed; use resend")
			}
		}
		return out, nil
	}
}

// MapSignupError converts bootstrap validation / conflict errors into API errors.
func MapSignupError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrEmailExists) {
		return apperr.Conflict("an account with this email already exists")
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "tenant name or tenant id"):
		return apperr.Validation("organization name is required", apperr.FieldIssue{Field: "orgName", Issue: "required"})
	case strings.Contains(msg, "email is required"), strings.Contains(msg, "email looks invalid"):
		return apperr.Validation("valid email is required", apperr.FieldIssue{Field: "email", Issue: "invalid"})
	case strings.Contains(msg, "name is required"):
		return apperr.Validation("name is required", apperr.FieldIssue{Field: "name", Issue: "required"})
	case strings.Contains(msg, "at least 12 characters"):
		return apperr.Validation("password must be at least 12 characters", apperr.FieldIssue{Field: "password", Issue: "too_short"})
	case strings.Contains(msg, "never allowed"), strings.Contains(msg, "password must be empty"):
		return apperr.Validation("password is not allowed", apperr.FieldIssue{Field: "password", Issue: "disallowed"})
	case strings.Contains(msg, "invalid plan"):
		return apperr.Validation("invalid plan", apperr.FieldIssue{Field: "plan", Issue: "invalid"})
	case strings.Contains(msg, "defaultLocale"):
		return apperr.Validation("defaultLocale must be en, fr, or ar", apperr.FieldIssue{Field: "defaultLocale", Issue: "invalid"})
	case strings.Contains(msg, "timezone"):
		return apperr.Validation("timezone must be a valid IANA timezone", apperr.FieldIssue{Field: "timezone", Issue: "invalid"})
	case strings.Contains(msg, "countryCode"):
		return apperr.Validation("countryCode must be ISO 3166-1 alpha-2", apperr.FieldIssue{Field: "countryCode", Issue: "invalid"})
	case strings.Contains(msg, "currency"):
		return apperr.Validation("currency must be ISO 4217", apperr.FieldIssue{Field: "currency", Issue: "invalid"})
	case strings.Contains(msg, "trialEndsAt is required"):
		return apperr.Validation("trialEndsAt is required when status is trialing", apperr.FieldIssue{Field: "trialEndsAt", Issue: "required"})
	case strings.Contains(msg, "trialEndsAt must be in the future"):
		return apperr.Validation("trialEndsAt must be in the future", apperr.FieldIssue{Field: "trialEndsAt", Issue: "invalid"})
	case strings.Contains(msg, "subscription status"):
		return apperr.Validation("subscription status must be active or trialing", apperr.FieldIssue{Field: "status", Issue: "invalid"})
	default:
		return apperr.Internal("signup failed", err)
	}
}

// MapProvisionError maps bootstrap errors for platform POST /tenants (field paths under tenant/subscription/initialAdmin).
func MapProvisionError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrEmailExists) {
		return apperr.Conflict("email already exists")
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "tenant name or tenant id"):
		return apperr.Validation("tenant name is required", apperr.FieldIssue{Field: "tenant.name", Issue: "required"})
	case strings.Contains(msg, "email is required"), strings.Contains(msg, "email looks invalid"):
		return apperr.Validation("valid email is required", apperr.FieldIssue{Field: "initialAdmin.email", Issue: "invalid"})
	case strings.Contains(msg, "name is required"):
		return apperr.Validation("admin name is required", apperr.FieldIssue{Field: "initialAdmin.name", Issue: "required"})
	case strings.Contains(msg, "invalid plan"):
		return apperr.Validation("invalid plan", apperr.FieldIssue{Field: "tenant.plan", Issue: "invalid"})
	case strings.Contains(msg, "defaultLocale"):
		return apperr.Validation("defaultLocale must be en, fr, or ar", apperr.FieldIssue{Field: "tenant.defaultLocale", Issue: "invalid"})
	case strings.Contains(msg, "timezone"):
		return apperr.Validation("timezone must be a valid IANA timezone", apperr.FieldIssue{Field: "tenant.timezone", Issue: "invalid"})
	case strings.Contains(msg, "countryCode"):
		return apperr.Validation("countryCode must be ISO 3166-1 alpha-2", apperr.FieldIssue{Field: "tenant.countryCode", Issue: "invalid"})
	case strings.Contains(msg, "currency"):
		return apperr.Validation("currency must be ISO 4217", apperr.FieldIssue{Field: "tenant.currency", Issue: "invalid"})
	case strings.Contains(msg, "trialEndsAt is required"):
		return apperr.Validation("trialEndsAt is required when status is trialing", apperr.FieldIssue{Field: "subscription.trialEndsAt", Issue: "required"})
	case strings.Contains(msg, "trialEndsAt must be in the future"):
		return apperr.Validation("trialEndsAt must be in the future", apperr.FieldIssue{Field: "subscription.trialEndsAt", Issue: "invalid"})
	case strings.Contains(msg, "subscription status"):
		return apperr.Validation("subscription status must be active or trialing", apperr.FieldIssue{Field: "subscription.status", Issue: "invalid"})
	case strings.Contains(msg, "at least 12 characters"):
		return apperr.Validation("password must be at least 12 characters", apperr.FieldIssue{Field: "initialAdmin.password", Issue: "too_short"})
	case strings.Contains(msg, "never allowed"), strings.Contains(msg, "password must be empty"):
		return apperr.Validation("password is not allowed", apperr.FieldIssue{Field: "initialAdmin.password", Issue: "disallowed"})
	default:
		return apperr.Internal("tenant provision failed", err)
	}
}
