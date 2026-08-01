package postgres

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Service reads tenant plan from Postgres (tenants.plan is source of truth).
type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) GetSubscription(ctx context.Context, tenantID string) (billing.Subscription, error) {
	var plan, status string
	err := s.Pool.QueryRow(ctx, `
		SELECT t.plan, COALESCE(sub.status, 'active')
		FROM tenants t
		LEFT JOIN subscriptions sub ON sub.tenant_id = t.id
		WHERE t.id = $1`, tenantID).Scan(&plan, &status)
	if err != nil {
		return billing.Subscription{}, apperr.NotFound("subscription")
	}
	plan = billing.NormalizePlan(plan)
	return billing.Subscription{
		TenantID:     tenantID,
		Plan:         plan,
		Status:       status,
		Entitlements: billing.PlanEntitlements(plan),
	}, nil
}

func (s *Service) Require(ctx context.Context, tenantID, entitlement string) error {
	sub, err := s.GetSubscription(ctx, tenantID)
	if err != nil {
		return err
	}
	if strings.EqualFold(sub.Status, "canceled") || strings.EqualFold(sub.Status, "suspended") {
		ae := apperr.Forbidden("subscription " + sub.Status)
		ae.Meta = map[string]string{"plan": sub.Plan, "status": sub.Status, "reason": "subscription_inactive"}
		return ae
	}
	if !billing.HasEntitlement(sub.Plan, entitlement) {
		return billing.PlanRequired(sub.Plan, entitlement)
	}
	return nil
}
