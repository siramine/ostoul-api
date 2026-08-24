package platformcontrol

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/paging"
)

// OperatorListFilter filters GET /platform/operators.
type OperatorListFilter struct {
	Q      string // email or name substring
	Status string // active | disabled | empty=all
	paging.Params
}

// CreateOperatorInput is POST /platform/operators.
type CreateOperatorInput struct {
	Email    string
	Name     string
	Password string
	Roles    []string
	Reason   string
}

// PatchOperatorInput is PATCH /platform/operators/{id}.
type PatchOperatorInput struct {
	Name                  *string
	Roles                 *[]string
	ForcePasswordReset    *bool
}

// OperatorAccount is the API shape for operator directory (no secrets).
type OperatorAccount struct {
	ID                    string     `json:"id"`
	Email                 string     `json:"email"`
	Name                  string     `json:"name"`
	Roles                 []string   `json:"roles"`
	Status                string     `json:"status"`
	MFAEnabled            bool       `json:"mfaEnabled"`
	PasswordResetRequired bool       `json:"passwordResetRequired"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
	LastLoginAt           *time.Time `json:"lastLoginAt,omitempty"`
}

// OperatorDirectory is Phase 6 operator CRUD (platform.operators permission).
type OperatorDirectory interface {
	List(ctx context.Context, f OperatorListFilter) (paging.Result[OperatorAccount], error)
	Get(ctx context.Context, id string) (OperatorAccount, error)
	Create(ctx context.Context, in CreateOperatorInput) (OperatorAccount, error)
	Patch(ctx context.Context, id string, in PatchOperatorInput) (OperatorAccount, error)
	Disable(ctx context.Context, id string) (OperatorAccount, error)
	CountActiveOwners(ctx context.Context) (int, error)
}

// ToAccount strips secrets from an Operator row.
func ToAccount(op Operator) OperatorAccount {
	return OperatorAccount{
		ID:                    op.ID,
		Email:                 op.Email,
		Name:                  op.Name,
		Roles:                 append([]string(nil), op.Roles...),
		Status:                op.Status,
		MFAEnabled:            op.MFAEnabled,
		PasswordResetRequired: op.PasswordResetRequired,
		CreatedAt:             op.CreatedAt,
		UpdatedAt:             op.UpdatedAt,
		LastLoginAt:           op.LastLoginAt,
	}
}

// HasRole reports whether roles includes the canonical platform role.
func HasRole(roles []string, role string) bool {
	want := NormalizeRole(role)
	for _, r := range roles {
		if NormalizeRole(r) == want {
			return true
		}
	}
	return false
}

// NormalizeOperatorRoles returns unique canonical roles or an error message.
func NormalizeOperatorRoles(roles []string) ([]string, string) {
	out := normalizeRoles(roles)
	if len(out) == 0 {
		return nil, "at least one role is required"
	}
	for _, r := range out {
		if !ValidRole(r) {
			return nil, "invalid role"
		}
	}
	return out, ""
}

// ValidateCreateOperator checks create input (password rules match CLI bootstrap).
func ValidateCreateOperator(in CreateOperatorInput) error {
	return ValidateBootstrap(BootstrapOptions{
		Email:    in.Email,
		Name:     in.Name,
		Password: in.Password,
		Roles:    in.Roles,
	})
}

// IsActiveOwner reports whether the account is an active PlatformOwner.
func IsActiveOwner(op OperatorAccount) bool {
	return strings.EqualFold(op.Status, StatusActive) && HasRole(op.Roles, RoleOwner)
}
