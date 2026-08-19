package v1

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// SsoLoginAPI is the login-affecting SSO surface.
type SsoLoginAPI interface {
	Discover(ctx context.Context, email string) (map[string]any, error)
	Start(ctx context.Context, connectionID, redirectURI string) (map[string]any, error)
	Callback(ctx context.Context, code, state, idToken string) (auth.TokenPair, auth.Principal, error)
}

func (h *Handler) requireEntitlement(w http.ResponseWriter, r *http.Request, flag string) bool {
	if h.deps.Billing == nil {
		if strings.EqualFold(h.deps.Env, "production") {
			httpx.WriteError(w, apperr.Unavailable("billing unavailable"))
			return false
		}
		return true
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return false
	}
	if err := h.deps.Billing.Require(r.Context(), tid, flag); err != nil {
		httpx.WriteError(w, err)
		return false
	}
	return true
}

func (h *Handler) hasEntitlement(ctx context.Context, tenantID, flag string) bool {
	if h.deps.Billing == nil {
		return !strings.EqualFold(h.deps.Env, "production")
	}
	return h.deps.Billing.Require(ctx, tenantID, flag) == nil
}

func (h *Handler) ensureQuota(w http.ResponseWriter, r *http.Request, tid, resource string) bool {
	if h.deps.Billing == nil {
		return true
	}
	if err := h.deps.Billing.EnsureQuota(r.Context(), tid, resource); err != nil {
		httpx.WriteError(w, err)
		return false
	}
	return true
}

// requireActiveSubscription blocks unpaid/canceled tenants on core APIs.
// Billing routes stay reachable so operators can recover (checkout/portal/admin plan).
func (h *Handler) requireActiveSubscription(w http.ResponseWriter, r *http.Request) bool {
	if subscriptionExempt(r.URL.Path) {
		return true
	}
	if h.deps.Billing == nil {
		if strings.EqualFold(h.deps.Env, "production") {
			httpx.WriteError(w, apperr.Unavailable("billing unavailable"))
			return false
		}
		return true
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return false
	}
	sub, err := h.deps.Billing.GetSubscription(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return false
	}
	if billing.InactiveSubscription(sub.Status) {
		httpx.WriteError(w, billing.SubscriptionInactive(sub.Plan, sub.Status))
		return false
	}
	return true
}

func subscriptionExempt(path string) bool {
	switch {
	case strings.HasPrefix(path, "/api/v1/billing/"):
		return true
	case strings.HasPrefix(path, "/api/v1/auth/"):
		return true
	case path == "/api/v1/orgs":
		return true
	default:
		return false
	}
}

func (h *Handler) getBillingSubscription(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing == nil {
		if strings.EqualFold(h.deps.Env, "production") {
			httpx.WriteError(w, apperr.Unavailable("billing unavailable"))
			return
		}
		limits := billing.LimitsForPlan("enterprise")
		httpx.WriteJSON(w, http.StatusOK, billing.Subscription{
			TenantID:           tid,
			Plan:               "enterprise",
			Status:             "active",
			Entitlements:       billing.PlanEntitlements("enterprise"),
			ProviderConfigured: false,
			CheckoutAvailable:  false,
			PortalAvailable:    false,
			Limits:             &limits,
			Usage:              &billing.PlanUsage{},
		})
		return
	}
	sub, err := h.deps.Billing.GetSubscription(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sub)
}

func (h *Handler) createBillingCheckout(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Unavailable("billing unavailable"))
		return
	}
	var body struct {
		Plan       string `json:"plan"`
		SuccessURL string `json:"successUrl"`
		CancelURL  string `json:"cancelUrl"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sess, err := h.deps.Billing.CreateCheckoutSession(r.Context(), tid, body.Plan, body.SuccessURL, body.CancelURL)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "billing.checkout", body.Plan)
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) createBillingPortal(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Unavailable("billing unavailable"))
		return
	}
	var body struct {
		ReturnURL string `json:"returnUrl"`
	}
	_ = httpx.DecodeJSON(r, &body)
	sess, err := h.deps.Billing.CreatePortalSession(r.Context(), tid, body.ReturnURL)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "billing.portal", tid)
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) patchBillingPlan(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Unavailable("billing unavailable"))
		return
	}
	// When Stripe is live, Admin plan PATCH is break-glass only (env + header).
	if h.deps.Billing.ProviderConfigured() {
		if !h.deps.AllowBillingPlanPatch || !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Ostoul-Break-Glass")), "billing-plan") {
			ae := apperr.Forbidden("use Stripe checkout/portal when billing provider is configured")
			ae.Meta = map[string]string{"reason": "stripe_live", "hint": "set OSTOUL_ALLOW_BILLING_PLAN_PATCH=true and X-Ostoul-Break-Glass: billing-plan"}
			httpx.WriteError(w, ae)
			return
		}
	}
	var body struct {
		Plan        string  `json:"plan"`
		Status      string  `json:"status"`
		TrialEndsAt *string `json:"trialEndsAt"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := billing.PlanUpdate{Plan: body.Plan, Status: body.Status}
	if body.TrialEndsAt != nil {
		raw := strings.TrimSpace(*body.TrialEndsAt)
		if raw == "" {
			httpx.WriteError(w, apperr.Validation("invalid trialEndsAt", apperr.FieldIssue{Field: "trialEndsAt", Issue: "must be RFC3339"}))
			return
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			httpx.WriteError(w, apperr.Validation("invalid trialEndsAt", apperr.FieldIssue{Field: "trialEndsAt", Issue: "must be RFC3339"}))
			return
		}
		tt := t.UTC()
		in.TrialEndsAt = &tt
	}
	sub, err := h.deps.Billing.SetPlan(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	action := "billing.plan.set"
	if h.deps.Billing.ProviderConfigured() {
		action = "billing.plan.set.break_glass"
	}
	if strings.EqualFold(sub.Status, "trialing") {
		action = "billing.trial.set"
		if h.deps.Billing.ProviderConfigured() {
			action = "billing.trial.set.break_glass"
		}
	}
	h.recordAudit(r, tid, action, body.Plan)
	httpx.WriteJSON(w, http.StatusOK, sub)
}

func (h *Handler) stripeWebhook(w http.ResponseWriter, r *http.Request) {
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Unavailable("billing unavailable"))
		return
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, apperr.Validation("invalid body"))
		return
	}
	sig := r.Header.Get("Stripe-Signature")
	if err := h.deps.Billing.HandleStripeWebhook(r.Context(), payload, sig); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"received": "true"})
}

func (h *Handler) ssoDiscover(w http.ResponseWriter, r *http.Request) {
	if h.deps.SsoLogin == nil {
		httpx.WriteError(w, apperr.Unavailable("sso login unavailable"))
		return
	}
	email := r.URL.Query().Get("email")
	if !h.allowAuthAttempt(w, r, email) {
		return
	}
	out, err := h.deps.SsoLogin.Discover(r.Context(), email)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) ssoStart(w http.ResponseWriter, r *http.Request) {
	if h.deps.SsoLogin == nil {
		httpx.WriteError(w, apperr.Unavailable("sso login unavailable"))
		return
	}
	var body struct {
		ConnectionID string `json:"connectionId"`
		Email        string `json:"email"`
		RedirectURI  string `json:"redirectUri"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.allowAuthAttempt(w, r, body.Email) {
		return
	}
	if body.ConnectionID == "" && body.Email != "" {
		disc, err := h.deps.SsoLogin.Discover(r.Context(), body.Email)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if found, _ := disc["found"].(bool); !found {
			httpx.WriteError(w, apperr.NotFound("sso connection"))
			return
		}
		body.ConnectionID, _ = disc["connectionId"].(string)
	}
	out, err := h.deps.SsoLogin.Start(r.Context(), body.ConnectionID, body.RedirectURI)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) ssoCallback(w http.ResponseWriter, r *http.Request) {
	if h.deps.SsoLogin == nil {
		httpx.WriteError(w, apperr.Unavailable("sso login unavailable"))
		return
	}
	if !h.allowAuthAttempt(w, r, "") {
		return
	}
	var body struct {
		Code    string `json:"code"`
		State   string `json:"state"`
		IDToken string `json:"idToken"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	tok, user, err := h.deps.SsoLogin.Callback(r.Context(), body.Code, body.State, body.IDToken)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// IPC W2 / D3: SSO skips Ostoul TOTP (IdP MFA trusted for MVP).
	h.recordAuditAs(r, user.TenantID, user.Email, "auth.login.sso", user.UserID)
	h.writeAuthSession(w, http.StatusOK, tok, user, nil)
}

func (h *Handler) downloadGdprRequest(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.requireEntitlement(w, r, billing.EntitlementGDPR) {
		return
	}
	if h.deps.Gdpr == nil || h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("gdpr download unavailable"))
		return
	}
	id := r.PathValue("id")
	req, err := h.deps.Gdpr.Get(r.Context(), tid, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !strings.EqualFold(req.Status, "completed") || strings.TrimSpace(req.ArtifactKey) == "" {
		httpx.WriteError(w, apperr.NotFound("gdpr export artifact"))
		return
	}
	obj, err := h.deps.Storage.Get(r.Context(), req.ArtifactKey)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer obj.Body.Close()
	name := req.ArtifactFileName
	if name == "" {
		name = "gdpr-export.json"
	}
	ct := req.ArtifactContentType
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, obj.Body)
}