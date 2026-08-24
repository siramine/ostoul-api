package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/billing/stripeclient"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Service reads/writes tenant plan + Stripe subscription metadata.
type Service struct {
	Pool   *pgxpool.Pool
	Stripe config.StripeConfig
	Client *stripeclient.Client
	// Now is optional clock override for tests.
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) ProviderConfigured() bool {
	return s != nil && s.Stripe.Configured()
}

func (s *Service) stripeClient() *stripeclient.Client {
	if s.Client != nil {
		return s.Client
	}
	if !s.Stripe.Configured() {
		return nil
	}
	return &stripeclient.Client{SecretKey: s.Stripe.SecretKey}
}

func (s *Service) GetSubscription(ctx context.Context, tenantID string) (billing.Subscription, error) {
	var plan, status, provider, customerID, subID string
	var cancelAt bool
	var periodEnd, trialEnds *time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT t.plan,
		       COALESCE(sub.status, 'active'),
		       COALESCE(sub.provider, ''),
		       COALESCE(sub.provider_customer_id, ''),
		       COALESCE(sub.provider_subscription_id, ''),
		       COALESCE(sub.cancel_at_period_end, false),
		       sub.current_period_end,
		       sub.trial_ends_at
		FROM tenants t
		LEFT JOIN subscriptions sub ON sub.tenant_id = t.id
		WHERE t.id = $1`, tenantID).Scan(
		&plan, &status, &provider, &customerID, &subID, &cancelAt, &periodEnd, &trialEnds)
	if err != nil {
		return billing.Subscription{}, apperr.NotFound("subscription")
	}
	plan = billing.NormalizePlan(plan)
	now := s.now()
	if billing.TrialExpired(status, trialEnds, now) {
		if err := s.expireTrial(ctx, tenantID); err != nil {
			return billing.Subscription{}, err
		}
		status = "expired"
	}
	out := billing.Subscription{
		TenantID:               tenantID,
		Plan:                   plan,
		Status:                 status,
		Entitlements:           billing.PlanEntitlements(plan),
		Provider:               provider,
		ProviderCustomerID:     customerID,
		ProviderSubscriptionID: subID,
		ProviderConfigured:     s.ProviderConfigured(),
		CancelAtPeriodEnd:      cancelAt,
		CheckoutAvailable:      s.ProviderConfigured() && s.anyPriceConfigured(),
		PortalAvailable:        s.ProviderConfigured() && customerID != "",
	}
	if s.ProviderConfigured() {
		out.StripeTestMode = billing.StripeTestMode(s.Stripe.SecretKey)
	}
	if periodEnd != nil {
		out.CurrentPeriodEnd = periodEnd.UTC().Format(time.RFC3339)
	}
	billing.AttachTrialFields(&out, trialEnds, now)
	limits := billing.LimitsForPlan(plan)
	out.Limits = &limits
	usage, err := s.tenantUsage(ctx, tenantID)
	if err != nil {
		return billing.Subscription{}, err
	}
	out.Usage = &usage
	return out, nil
}

func (s *Service) tenantUsage(ctx context.Context, tenantID string) (billing.PlanUsage, error) {
	var usage billing.PlanUsage
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM vehicles WHERE tenant_id=$1`, tenantID).Scan(&usage.Vehicles); err != nil {
		return billing.PlanUsage{}, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE tenant_id=$1`, tenantID).Scan(&usage.Devices); err != nil {
		return billing.PlanUsage{}, err
	}
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM org_users
		WHERE tenant_id=$1 AND lower(status) NOT IN ('erased','disabled')`, tenantID).Scan(&usage.Seats); err != nil {
		return billing.PlanUsage{}, err
	}
	return usage, nil
}

func (s *Service) expireTrial(ctx context.Context, tenantID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE subscriptions
		SET status = 'expired', updated_at = now()
		WHERE tenant_id = $1 AND lower(status) = 'trialing'`, tenantID)
	return err
}

func (s *Service) Require(ctx context.Context, tenantID, entitlement string) error {
	sub, err := s.GetSubscription(ctx, tenantID)
	if err != nil {
		return err
	}
	if billing.InactiveSubscription(sub.Status) {
		return billing.SubscriptionInactive(sub.Plan, sub.Status)
	}
	if !billing.HasEntitlement(sub.Plan, entitlement) {
		return billing.PlanRequired(sub.Plan, entitlement)
	}
	return nil
}

// EnsureQuota rejects creates when the tenant is at or over the plan cap.
func (s *Service) EnsureQuota(ctx context.Context, tenantID, resource string) error {
	sub, err := s.GetSubscription(ctx, tenantID)
	if err != nil {
		return err
	}
	limits := billing.LimitsForPlan(sub.Plan)
	var limit int
	var count int
	switch strings.ToLower(strings.TrimSpace(resource)) {
	case billing.QuotaVehicles:
		limit = limits.MaxVehicles
		if limit == 0 {
			return nil
		}
		err = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM vehicles WHERE tenant_id=$1`, tenantID).Scan(&count)
	case billing.QuotaDevices:
		limit = limits.MaxDevices
		if limit == 0 {
			return nil
		}
		err = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE tenant_id=$1`, tenantID).Scan(&count)
	case billing.QuotaSeats:
		limit = limits.MaxSeats
		if limit == 0 {
			return nil
		}
		err = s.Pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM org_users
			WHERE tenant_id=$1 AND lower(status) NOT IN ('erased','disabled')`, tenantID).Scan(&count)
	default:
		return apperr.Validation("unknown quota resource", apperr.FieldIssue{Field: "resource", Issue: "must be vehicles, devices, or seats"})
	}
	if err != nil {
		return err
	}
	if count >= limit {
		return billing.QuotaExceeded(resource, limit, count)
	}
	return nil
}

func (s *Service) SetPlan(ctx context.Context, tenantID string, in billing.PlanUpdate) (billing.Subscription, error) {
	plan := billing.NormalizePlan(in.Plan)
	if !billing.ValidPlan(plan) {
		return billing.Subscription{}, apperr.Validation("invalid plan", apperr.FieldIssue{Field: "plan", Issue: "must be starter, professional, or enterprise"})
	}

	tag, err := s.Pool.Exec(ctx, `UPDATE tenants SET plan=$2 WHERE id=$1`, tenantID, plan)
	if err != nil {
		return billing.Subscription{}, err
	}
	if tag.RowsAffected() == 0 {
		return billing.Subscription{}, apperr.NotFound("tenant")
	}

	if in.KeepStatus {
		_, err = s.Pool.Exec(ctx, `
			INSERT INTO subscriptions (tenant_id, plan, status, updated_at)
			VALUES ($1, $2, 'active', now())
			ON CONFLICT (tenant_id) DO UPDATE
			SET plan = EXCLUDED.plan,
			    updated_at = now()`, tenantID, plan)
		if err != nil {
			return billing.Subscription{}, err
		}
		return s.GetSubscription(ctx, tenantID)
	}

	status := strings.ToLower(strings.TrimSpace(in.Status))
	var trialEnds *time.Time
	switch status {
	case "":
		if in.TrialEndsAt != nil {
			status = "trialing"
			trialEnds = in.TrialEndsAt
		} else {
			status = "active"
		}
	case "active":
		trialEnds = nil
	case "trialing":
		if in.TrialEndsAt == nil {
			return billing.Subscription{}, apperr.Validation("trial end required", apperr.FieldIssue{Field: "trialEndsAt", Issue: "required when status is trialing"})
		}
		trialEnds = in.TrialEndsAt
	default:
		return billing.Subscription{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "must be active or trialing"})
	}
	if status == "trialing" {
		if trialEnds == nil || !trialEnds.After(s.now()) {
			return billing.Subscription{}, apperr.Validation("trial end must be in the future", apperr.FieldIssue{Field: "trialEndsAt", Issue: "must be in the future"})
		}
		t := trialEnds.UTC()
		trialEnds = &t
	}

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO subscriptions (tenant_id, plan, status, trial_ends_at, updated_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (tenant_id) DO UPDATE
		SET plan = EXCLUDED.plan,
		    status = EXCLUDED.status,
		    trial_ends_at = EXCLUDED.trial_ends_at,
		    updated_at = now()`, tenantID, plan, status, trialEnds)
	if err != nil {
		return billing.Subscription{}, err
	}
	return s.GetSubscription(ctx, tenantID)
}

func (s *Service) SetSubscriptionStatus(ctx context.Context, tenantID, status string) (billing.Subscription, error) {
	tenantID = strings.TrimSpace(tenantID)
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "active", "suspended":
	default:
		return billing.Subscription{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "must be active or suspended"})
	}

	var plan string
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(lower(plan), ''), 'starter') FROM tenants WHERE id=$1`, tenantID).Scan(&plan)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return billing.Subscription{}, apperr.NotFound("tenant")
		}
		return billing.Subscription{}, err
	}
	plan = billing.NormalizePlan(plan)

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO subscriptions (tenant_id, plan, status, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (tenant_id) DO UPDATE
		SET status = EXCLUDED.status,
		    updated_at = now()`, tenantID, plan, status)
	if err != nil {
		return billing.Subscription{}, err
	}
	return s.GetSubscription(ctx, tenantID)
}

func (s *Service) CreateCheckoutSession(ctx context.Context, tenantID, plan, successURL, cancelURL string) (billing.CheckoutSession, error) {
	client := s.stripeClient()
	if client == nil {
		return billing.CheckoutSession{}, apperr.Unavailable("stripe not configured")
	}
	plan = billing.NormalizePlan(plan)
	if !billing.ValidPlan(plan) {
		return billing.CheckoutSession{}, apperr.Validation("invalid plan", apperr.FieldIssue{Field: "plan", Issue: "must be starter, professional, or enterprise"})
	}
	priceID := s.priceForPlan(plan)
	if priceID == "" {
		return billing.CheckoutSession{}, apperr.Unavailable("stripe price not configured for plan " + plan)
	}
	success := strings.TrimSpace(successURL)
	if success == "" {
		success = s.Stripe.SuccessURL
	}
	cancel := strings.TrimSpace(cancelURL)
	if cancel == "" {
		cancel = s.Stripe.CancelURL
	}
	var customerID, email string
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sub.provider_customer_id, '')
		FROM subscriptions sub WHERE sub.tenant_id=$1`, tenantID).Scan(&customerID)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT email FROM org_users WHERE tenant_id=$1 AND role ILIKE 'admin%' ORDER BY email LIMIT 1),
			(SELECT email FROM users u
			 JOIN org_users ou ON ou.user_id = u.id
			 WHERE ou.tenant_id=$1 ORDER BY u.email LIMIT 1),
			'')`, tenantID).Scan(&email)

	_, url, err := client.CreateCheckoutSession(ctx, stripeclient.CheckoutParams{
		TenantID:      tenantID,
		Plan:          plan,
		PriceID:       priceID,
		SuccessURL:    success,
		CancelURL:     cancel,
		CustomerID:    customerID,
		CustomerEmail: email,
	})
	if err != nil {
		return billing.CheckoutSession{}, apperr.Unavailable("stripe checkout: " + err.Error())
	}
	return billing.CheckoutSession{URL: url}, nil
}

func (s *Service) CreatePortalSession(ctx context.Context, tenantID, returnURL string) (billing.PortalSession, error) {
	client := s.stripeClient()
	if client == nil {
		return billing.PortalSession{}, apperr.Unavailable("stripe not configured")
	}
	var customerID string
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(provider_customer_id, '') FROM subscriptions WHERE tenant_id=$1`, tenantID).Scan(&customerID)
	if err != nil || customerID == "" {
		return billing.PortalSession{}, apperr.Validation("no stripe customer for tenant; complete checkout first")
	}
	ret := strings.TrimSpace(returnURL)
	if ret == "" {
		ret = s.Stripe.PortalReturnURL
	}
	url, err := client.CreatePortalSession(ctx, customerID, ret)
	if err != nil {
		return billing.PortalSession{}, apperr.Unavailable("stripe portal: " + err.Error())
	}
	return billing.PortalSession{URL: url}, nil
}

func (s *Service) HandleStripeWebhook(ctx context.Context, payload []byte, sigHeader string) error {
	if !s.ProviderConfigured() {
		return apperr.Unavailable("stripe not configured")
	}
	if err := stripeclient.VerifyWebhookSignature(payload, sigHeader, s.Stripe.WebhookSecret, 5*time.Minute); err != nil {
		ae := apperr.Unauthorized("invalid stripe signature")
		ae.Meta = map[string]string{"reason": "stripe_signature"}
		return ae
	}
	ev, err := stripeclient.ParseEvent(payload)
	if err != nil {
		return apperr.Validation("invalid stripe event")
	}
	obj, err := stripeclient.UnwrapObject(ev)
	if err != nil {
		return apperr.Validation("invalid stripe event data")
	}
	switch ev.Type {
	case "checkout.session.completed":
		return s.applyCheckoutCompleted(ctx, obj)
	case "customer.subscription.updated", "customer.subscription.created":
		return s.applySubscription(ctx, obj, false)
	case "customer.subscription.deleted":
		return s.applySubscription(ctx, obj, true)
	case "invoice.payment_failed", "invoice.payment_succeeded":
		status, ok := billing.SubscriptionStatusForInvoiceEvent(ev.Type)
		if !ok {
			return nil
		}
		return s.applyInvoiceStatus(ctx, obj, status)
	default:
		return nil
	}
}

func (s *Service) applyInvoiceStatus(ctx context.Context, raw json.RawMessage, status string) error {
	var inv struct {
		Customer     string `json:"customer"`
		Subscription string `json:"subscription"`
	}
	if err := json.Unmarshal(raw, &inv); err != nil {
		return err
	}
	var tenantID string
	_ = s.Pool.QueryRow(ctx, `
		SELECT tenant_id FROM subscriptions
		WHERE provider_subscription_id=$1 OR provider_customer_id=$2
		LIMIT 1`, inv.Subscription, inv.Customer).Scan(&tenantID)
	if tenantID == "" {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE subscriptions
		SET status=$2,
		    trial_ends_at = CASE WHEN $2 = 'active' THEN NULL ELSE trial_ends_at END,
		    updated_at=now()
		WHERE tenant_id=$1`, tenantID, status)
	return err
}

func (s *Service) applyCheckoutCompleted(ctx context.Context, raw json.RawMessage) error {
	var sess struct {
		Customer          string `json:"customer"`
		Subscription      string `json:"subscription"`
		ClientReferenceID string `json:"client_reference_id"`
		Metadata          struct {
			TenantID string `json:"tenant_id"`
			Plan     string `json:"plan"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &sess); err != nil {
		return err
	}
	tenantID := strings.TrimSpace(sess.Metadata.TenantID)
	if tenantID == "" {
		tenantID = strings.TrimSpace(sess.ClientReferenceID)
	}
	if tenantID == "" {
		return nil
	}
	plan := billing.NormalizePlan(sess.Metadata.Plan)
	if !billing.ValidPlan(plan) {
		plan = ""
	}
	return s.upsertProvider(ctx, tenantID, sess.Customer, sess.Subscription, plan, "active", nil, false, nil)
}

func (s *Service) applySubscription(ctx context.Context, raw json.RawMessage, deleted bool) error {
	var sub struct {
		ID                string `json:"id"`
		Customer          string `json:"customer"`
		Status            string `json:"status"`
		CancelAtPeriodEnd bool   `json:"cancel_at_period_end"`
		CurrentPeriodEnd  int64  `json:"current_period_end"`
		TrialEnd          int64  `json:"trial_end"`
		Metadata          struct {
			TenantID string `json:"tenant_id"`
			Plan     string `json:"plan"`
		} `json:"metadata"`
		Items struct {
			Data []struct {
				Price struct {
					ID string `json:"id"`
				} `json:"price"`
			} `json:"data"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &sub); err != nil {
		return err
	}
	tenantID := strings.TrimSpace(sub.Metadata.TenantID)
	if tenantID == "" {
		_ = s.Pool.QueryRow(ctx, `
			SELECT tenant_id FROM subscriptions
			WHERE provider_subscription_id=$1 OR provider_customer_id=$2
			LIMIT 1`, sub.ID, sub.Customer).Scan(&tenantID)
	}
	if tenantID == "" {
		return nil
	}
	plan := billing.NormalizePlan(sub.Metadata.Plan)
	if !billing.ValidPlan(plan) && len(sub.Items.Data) > 0 {
		plan = s.planForPrice(sub.Items.Data[0].Price.ID)
	}
	status := strings.TrimSpace(sub.Status)
	if status == "" {
		status = "active"
	}
	if deleted {
		status = "canceled"
		if plan == "" {
			plan = "starter"
		}
	}
	var period *time.Time
	if sub.CurrentPeriodEnd > 0 {
		t := time.Unix(sub.CurrentPeriodEnd, 0).UTC()
		period = &t
	}
	var trialEnds *time.Time
	if strings.EqualFold(status, "trialing") && sub.TrialEnd > 0 {
		t := time.Unix(sub.TrialEnd, 0).UTC()
		trialEnds = &t
	} else if strings.EqualFold(status, "active") || deleted {
		trialEnds = nil
	}
	return s.upsertProvider(ctx, tenantID, sub.Customer, sub.ID, plan, status, period, sub.CancelAtPeriodEnd, trialEnds)
}

func (s *Service) upsertProvider(ctx context.Context, tenantID, customerID, subscriptionID, plan, status string, periodEnd *time.Time, cancelAt bool, trialEnds *time.Time) error {
	if plan != "" && billing.ValidPlan(plan) {
		_, err := s.Pool.Exec(ctx, `UPDATE tenants SET plan=$2 WHERE id=$1`, tenantID, plan)
		if err != nil {
			return err
		}
	} else {
		_ = s.Pool.QueryRow(ctx, `SELECT plan FROM tenants WHERE id=$1`, tenantID).Scan(&plan)
		plan = billing.NormalizePlan(plan)
	}
	if status == "" {
		status = "active"
	}
	clearTrial := strings.EqualFold(status, "active") || strings.EqualFold(status, "canceled") || strings.EqualFold(status, "cancelled")
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO subscriptions (
			tenant_id, plan, status, provider, provider_customer_id, provider_subscription_id,
			current_period_end, cancel_at_period_end, trial_ends_at, updated_at
		) VALUES ($1,$2,$3,'stripe',$4,$5,$6,$7,$8,now())
		ON CONFLICT (tenant_id) DO UPDATE SET
			plan = CASE WHEN EXCLUDED.plan <> '' THEN EXCLUDED.plan ELSE subscriptions.plan END,
			status = EXCLUDED.status,
			provider = 'stripe',
			provider_customer_id = CASE WHEN EXCLUDED.provider_customer_id <> '' THEN EXCLUDED.provider_customer_id ELSE subscriptions.provider_customer_id END,
			provider_subscription_id = CASE WHEN EXCLUDED.provider_subscription_id <> '' THEN EXCLUDED.provider_subscription_id ELSE subscriptions.provider_subscription_id END,
			current_period_end = COALESCE(EXCLUDED.current_period_end, subscriptions.current_period_end),
			cancel_at_period_end = EXCLUDED.cancel_at_period_end,
			trial_ends_at = CASE
				WHEN $9 THEN NULL
				WHEN EXCLUDED.trial_ends_at IS NOT NULL THEN EXCLUDED.trial_ends_at
				ELSE subscriptions.trial_ends_at
			END,
			updated_at = now()`,
		tenantID, plan, status, customerID, subscriptionID, periodEnd, cancelAt, trialEnds, clearTrial)
	return err
}

func (s *Service) priceForPlan(plan string) string {
	switch billing.NormalizePlan(plan) {
	case "starter":
		return strings.TrimSpace(s.Stripe.PriceStarter)
	case "professional":
		return strings.TrimSpace(s.Stripe.PriceProfessional)
	case "enterprise":
		return strings.TrimSpace(s.Stripe.PriceEnterprise)
	default:
		return ""
	}
}

func (s *Service) planForPrice(priceID string) string {
	priceID = strings.TrimSpace(priceID)
	switch priceID {
	case strings.TrimSpace(s.Stripe.PriceStarter):
		return "starter"
	case strings.TrimSpace(s.Stripe.PriceProfessional):
		return "professional"
	case strings.TrimSpace(s.Stripe.PriceEnterprise):
		return "enterprise"
	default:
		return ""
	}
}

func (s *Service) anyPriceConfigured() bool {
	return s.priceForPlan("starter") != "" ||
		s.priceForPlan("professional") != "" ||
		s.priceForPlan("enterprise") != ""
}
