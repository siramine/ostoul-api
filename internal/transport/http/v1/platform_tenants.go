package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

func (h *Handler) registerPlatformTenantRoutes() {
	h.mux.Handle("GET /api/v1/platform/tenants", h.requirePlatform(true, platformcontrol.PermRead, h.platformListTenants))
	h.mux.Handle("POST /api/v1/platform/tenants", h.requirePlatform(true, platformcontrol.PermWrite, h.platformCreateTenant))
	h.mux.Handle("GET /api/v1/platform/tenants/{tenantId}", h.requirePlatform(true, platformcontrol.PermRead, h.platformGetTenant))
	h.mux.Handle("PATCH /api/v1/platform/tenants/{tenantId}", h.requirePlatform(true, platformcontrol.PermWrite, h.platformPatchTenant))
	h.mux.Handle("GET /api/v1/platform/tenants/{tenantId}/subscription", h.requirePlatform(true, platformcontrol.PermRead, h.platformGetTenantSubscription))
	h.mux.Handle("PATCH /api/v1/platform/tenants/{tenantId}/subscription", h.requirePlatform(true, platformcontrol.PermBilling, h.platformPatchTenantSubscription))
	h.mux.Handle("POST /api/v1/platform/tenants/{tenantId}/suspend", h.requirePlatform(true, platformcontrol.PermBilling, h.platformSuspendTenant))
	h.mux.Handle("POST /api/v1/platform/tenants/{tenantId}/reactivate", h.requirePlatform(true, platformcontrol.PermBilling, h.platformReactivateTenant))
	h.mux.Handle("POST /api/v1/platform/tenants/{tenantId}/admins/{userId}/resend-invite", h.requirePlatform(true, platformcontrol.PermWrite, h.platformResendAdminInvite))
	h.mux.Handle("GET /api/v1/platform/tenants/{tenantId}/usage", h.requirePlatform(true, platformcontrol.PermRead, h.platformGetTenantUsage))
	h.mux.Handle("GET /api/v1/platform/tenants/{tenantId}/health", h.requirePlatform(true, platformcontrol.PermRead, h.platformGetTenantHealth))
	h.mux.Handle("GET /api/v1/platform/tenants/{tenantId}/users", h.requirePlatform(true, platformcontrol.PermRead, h.platformGetTenantUsers))
	h.mux.Handle("GET /api/v1/platform/tenants/{tenantId}/reliability/summary", h.requirePlatform(true, platformcontrol.PermRead, h.platformGetTenantReliability))
	h.mux.Handle("GET /api/v1/platform/tenants/{tenantId}/audit", h.requirePlatform(true, platformcontrol.PermRead, h.platformGetTenantAudit))
}

type platformCreateTenantBody struct {
	Tenant struct {
		Name          string `json:"name"`
		Plan          string `json:"plan"`
		DefaultLocale string `json:"defaultLocale"`
		Timezone      string `json:"timezone"`
		CountryCode   string `json:"countryCode"`
		Currency      string `json:"currency"`
	} `json:"tenant"`
	Subscription struct {
		Status      string `json:"status"`
		TrialEndsAt string `json:"trialEndsAt"`
	} `json:"subscription"`
	InitialAdmin struct {
		Email      string `json:"email"`
		Name       string `json:"name"`
		InviteOnly *bool  `json:"inviteOnly"`
		Password   string `json:"password"`
	} `json:"initialAdmin"`
	Reason string `json:"reason"`
}

func (h *Handler) platformCreateTenant(w http.ResponseWriter, r *http.Request) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.PlatformBootstrap == nil {
		httpx.WriteError(w, apperr.Internal("platform provision unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}

	var body platformCreateTenantBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		httpx.WriteError(w, apperr.Validation("reason is required", apperr.FieldIssue{Field: "reason", Issue: "required"}))
		return
	}

	inviteOnly := true
	if body.InitialAdmin.InviteOnly != nil {
		inviteOnly = *body.InitialAdmin.InviteOnly
	}

	opts := bootstrap.Options{
		TenantName:         body.Tenant.Name,
		Plan:               body.Tenant.Plan,
		DefaultLocale:      body.Tenant.DefaultLocale,
		Timezone:           body.Tenant.Timezone,
		CountryCode:        body.Tenant.CountryCode,
		Currency:           body.Tenant.Currency,
		Email:              body.InitialAdmin.Email,
		Name:               body.InitialAdmin.Name,
		Password:           body.InitialAdmin.Password,
		InviteOnly:         inviteOnly,
		SubscriptionStatus: body.Subscription.Status,
		ClientIP:           clientIP(r),
		UserAgent:          strings.TrimSpace(r.Header.Get("User-Agent")),
	}
	if trialRaw := strings.TrimSpace(body.Subscription.TrialEndsAt); trialRaw != "" {
		t, err := time.Parse(time.RFC3339, trialRaw)
		if err != nil {
			httpx.WriteError(w, apperr.Validation("trialEndsAt must be RFC3339", apperr.FieldIssue{Field: "subscription.trialEndsAt", Issue: "invalid"}))
			return
		}
		opts.TrialEndsAt = &t
	}

	res, err := h.deps.PlatformBootstrap(r.Context(), opts)
	if err != nil {
		httpx.WriteError(w, bootstrap.MapProvisionError(err))
		return
	}

	inviteSent := false
	if inviteOnly {
		inviter := p.Name
		if inviter == "" {
			inviter = p.Email
		}
		if err := h.issuePlatformInvite(r.Context(), res.UserID, res.Email, body.Tenant.Name, inviter); err == nil {
			inviteSent = true
		}
	}

	subStatus := strings.ToLower(strings.TrimSpace(body.Subscription.Status))
	if subStatus == "" {
		subStatus = "active"
	}

	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.tenant.create",
			TargetTenantID: res.TenantID,
			TargetResource: "tenant",
			Reason:         reason,
			AfterData: map[string]any{
				"tenantId":    res.TenantID,
				"plan":        res.Plan,
				"adminEmail":  res.Email,
				"adminUserId": res.UserID,
				"inviteOnly":  inviteOnly,
				"inviteSent":  inviteSent,
				"status":      subStatus,
			},
			IP:        ip,
			UserAgent: ua,
			RequestID: strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}

	out := map[string]any{
		"id":         res.TenantID,
		"adminUserId": res.UserID,
		"inviteSent": inviteSent,
	}
	if h.deps.PlatformTenants != nil {
		if sum, err := h.deps.PlatformTenants.Get(r.Context(), res.TenantID); err == nil {
			httpx.WriteJSON(w, http.StatusCreated, map[string]any{
				"tenant":      sum,
				"adminUserId": res.UserID,
				"inviteSent":  inviteSent,
			})
			return
		}
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) platformListTenants(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformTenants == nil {
		httpx.WriteError(w, apperr.Internal("platform tenants unavailable", nil))
		return
	}
	q := r.URL.Query()
	f := platformcontrol.ListTenantsFilter{
		Query:        q.Get("q"),
		Status:       q.Get("status"),
		Plan:         q.Get("plan"),
		BillingAlert: q.Get("billingAlert"),
		Sort:         q.Get("sort"),
		Params:       platformPaging(r),
	}
	res, err := h.deps.PlatformTenants.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) platformGetTenant(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformTenants == nil {
		httpx.WriteError(w, apperr.Internal("platform tenants unavailable", nil))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	sum, err := h.deps.PlatformTenants.Get(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sum)
}

type platformPatchTenantBody struct {
	Name          *string `json:"name"`
	CountryCode   *string `json:"countryCode"`
	Timezone      *string `json:"timezone"`
	DefaultLocale *string `json:"defaultLocale"`
	Currency      *string `json:"currency"`
	InternalNotes *string `json:"internalNotes"`
}

func (h *Handler) platformPatchTenant(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformTenants == nil {
		httpx.WriteError(w, apperr.Internal("platform tenants unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	before, err := h.deps.PlatformTenants.Get(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	var body platformPatchTenantBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	patch := platformcontrol.TenantPatch{
		Name:          body.Name,
		CountryCode:   body.CountryCode,
		Timezone:      body.Timezone,
		DefaultLocale: body.DefaultLocale,
		Currency:      body.Currency,
		InternalNotes: body.InternalNotes,
	}
	if patch.Name == nil && patch.CountryCode == nil && patch.Timezone == nil &&
		patch.DefaultLocale == nil && patch.Currency == nil && patch.InternalNotes == nil {
		httpx.WriteError(w, apperr.Validation("no fields to update", apperr.FieldIssue{Field: "body", Issue: "empty"}))
		return
	}

	after, err := h.deps.PlatformTenants.Patch(r.Context(), tid, patch)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.tenant.update",
			TargetTenantID: tid,
			TargetResource: "tenant",
			BeforeData:     tenantMetadataAudit(before),
			AfterData:      tenantMetadataAudit(after),
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, after)
}

type platformPatchSubscriptionBody struct {
	Plan   string `json:"plan"`
	Reason string `json:"reason"`
}

func (h *Handler) platformPatchTenantSubscription(w http.ResponseWriter, r *http.Request) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Internal("billing unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}

	var body platformPatchSubscriptionBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		httpx.WriteError(w, apperr.Validation("reason is required", apperr.FieldIssue{Field: "reason", Issue: "required"}))
		return
	}
	plan := strings.TrimSpace(body.Plan)
	if plan == "" {
		httpx.WriteError(w, apperr.Validation("plan is required", apperr.FieldIssue{Field: "plan", Issue: "required"}))
		return
	}

	before, err := h.deps.Billing.GetSubscription(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	after, err := h.deps.Billing.SetPlan(r.Context(), tid, billing.PlanUpdate{
		Plan:       plan,
		KeepStatus: true,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.tenant.subscription.update",
			TargetTenantID: tid,
			TargetResource: "subscription",
			Reason:         reason,
			BeforeData:     map[string]any{"plan": before.Plan, "status": before.Status},
			AfterData:      map[string]any{"plan": after.Plan, "status": after.Status},
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, after)
}

type platformReasonBody struct {
	Reason string `json:"reason"`
}

func (h *Handler) platformSuspendTenant(w http.ResponseWriter, r *http.Request) {
	h.platformSetTenantSubscriptionStatus(w, r, "suspended", "platform.tenant.suspend")
}

func (h *Handler) platformReactivateTenant(w http.ResponseWriter, r *http.Request) {
	h.platformSetTenantSubscriptionStatus(w, r, "active", "platform.tenant.reactivate")
}

func (h *Handler) platformSetTenantSubscriptionStatus(w http.ResponseWriter, r *http.Request, status, auditAction string) {
	if err := h.requireMFAStepUp(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Internal("billing unavailable", nil))
		return
	}
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}

	var body platformReasonBody
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		httpx.WriteError(w, apperr.Validation("reason is required", apperr.FieldIssue{Field: "reason", Issue: "required"}))
		return
	}

	before, err := h.deps.Billing.GetSubscription(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	after, err := h.deps.Billing.SetSubscriptionStatus(r.Context(), tid, status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         auditAction,
			TargetTenantID: tid,
			TargetResource: "subscription",
			Reason:         reason,
			BeforeData:     map[string]any{"status": before.Status, "plan": before.Plan},
			AfterData:      map[string]any{"status": after.Status, "plan": after.Plan},
			IP:             ip,
			UserAgent:      ua,
			RequestID:      strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, after)
}

type platformResendInviteBody struct {
	Reason string `json:"reason"`
}

func (h *Handler) platformResendAdminInvite(w http.ResponseWriter, r *http.Request) {
	p, ok := platformcontrol.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	userID := strings.TrimSpace(r.PathValue("userId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if userID == "" {
		httpx.WriteError(w, apperr.NotFound("user"))
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}

	var body platformResendInviteBody
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body) // optional; reason may be omitted
	}
	reason := strings.TrimSpace(body.Reason)

	admin, err := h.resolvePlatformAdmin(r, tid, userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	authUserID := strings.TrimSpace(admin.UserID)
	if authUserID == "" {
		authUserID = strings.TrimSpace(admin.ID)
	}
	if authUserID == "" || strings.TrimSpace(admin.Email) == "" {
		httpx.WriteError(w, apperr.Validation("admin has no inviteable identity", apperr.FieldIssue{Field: "userId", Issue: "invalid"}))
		return
	}

	tenantName := tid
	if h.deps.PlatformTenants != nil {
		if sum, err := h.deps.PlatformTenants.Get(r.Context(), tid); err == nil {
			tenantName = sum.Name
		}
	}
	inviter := p.Name
	if inviter == "" {
		inviter = p.Email
	}
	if err := h.issuePlatformInvite(r.Context(), authUserID, admin.Email, tenantName, inviter); err != nil {
		httpx.WriteError(w, err)
		return
	}

	if h.deps.PlatformAuditor != nil {
		ip, ua := requestMeta(r)
		_, _ = h.deps.PlatformAuditor.Record(r.Context(), platformcontrol.AuditRecordInput{
			OperatorID:     p.OperatorID,
			OperatorEmail:  p.Email,
			Action:         "platform.tenant.invite.resend",
			TargetTenantID: tid,
			TargetResource: "admin_invite",
			Reason:         reason,
			AfterData: map[string]any{
				"userId": authUserID,
				"email":  admin.Email,
				"role":   admin.Role,
			},
			IP:        ip,
			UserAgent: ua,
			RequestID: strings.TrimSpace(r.Header.Get("X-Request-Id")),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"userId":  authUserID,
		"email":   admin.Email,
		"resent":  true,
	})
}

func (h *Handler) issuePlatformInvite(ctx context.Context, userID, email, orgName, inviterName string) error {
	if h.deps.PlatformIssueInvite != nil {
		return h.deps.PlatformIssueInvite(ctx, userID, email, orgName, inviterName)
	}
	if h.deps.Identity == nil {
		return apperr.Unavailable("invite email is not configured")
	}
	return h.deps.Identity.IssueInvite(ctx, userID, email, orgName, inviterName)
}

func (h *Handler) resolvePlatformAdmin(r *http.Request, tenantID, userID string) (catalog.OrgUser, error) {
	// Prefer org_users.id lookup, then match auth user_id.
	if u, err := h.deps.Catalog.GetOrgUser(r.Context(), tenantID, userID); err == nil {
		if !isPlatformAdminRole(u.Role) {
			return catalog.OrgUser{}, apperr.Validation("user is not an Admin", apperr.FieldIssue{Field: "userId", Issue: "not_admin"})
		}
		return u, nil
	}
	items, err := h.deps.Catalog.ListOrgUsers(r.Context(), tenantID)
	if err != nil {
		return catalog.OrgUser{}, err
	}
	for _, u := range items {
		if strings.EqualFold(strings.TrimSpace(u.UserID), userID) || strings.EqualFold(strings.TrimSpace(u.ID), userID) {
			if !isPlatformAdminRole(u.Role) {
				return catalog.OrgUser{}, apperr.Validation("user is not an Admin", apperr.FieldIssue{Field: "userId", Issue: "not_admin"})
			}
			return u, nil
		}
	}
	return catalog.OrgUser{}, apperr.NotFound("user")
}

func isPlatformAdminRole(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "Admin")
}

func tenantMetadataAudit(sum platformcontrol.TenantSummary) map[string]any {
	return map[string]any{
		"name":          sum.Name,
		"countryCode":   sum.CountryCode,
		"timezone":      sum.Timezone,
		"defaultLocale": sum.DefaultLocale,
		"currency":      sum.Currency,
		"internalNotes": sum.InternalNotes,
	}
}

func (h *Handler) platformGetTenantSubscription(w http.ResponseWriter, r *http.Request) {
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Internal("billing unavailable", nil))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sub, err := h.deps.Billing.GetSubscription(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sub)
}

func (h *Handler) platformGetTenantUsage(w http.ResponseWriter, r *http.Request) {
	if h.deps.Billing == nil {
		httpx.WriteError(w, apperr.Internal("billing unavailable", nil))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sub, err := h.deps.Billing.GetSubscription(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var usage billing.PlanUsage
	var limits billing.PlanLimits
	if sub.Usage != nil {
		usage = *sub.Usage
	}
	if sub.Limits != nil {
		limits = *sub.Limits
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"tenantId": tid,
		"plan":     sub.Plan,
		"limits":   limits,
		"usage":    usage,
		"quotaUtilization": platformcontrol.QuotaUtilization{
			Vehicles: platformcontrol.QuotaRatio(usage.Vehicles, limits.MaxVehicles),
			Devices:  platformcontrol.QuotaRatio(usage.Devices, limits.MaxDevices),
			Seats:    platformcontrol.QuotaRatio(usage.Seats, limits.MaxSeats),
		},
	})
}

func (h *Handler) platformGetTenantHealth(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformTenants == nil {
		httpx.WriteError(w, apperr.Internal("platform tenants unavailable", nil))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	sum, err := h.deps.PlatformTenants.Get(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	in := platformcontrol.HealthInputs{
		SubscriptionStatus: sum.Status,
		DeviceCount:        sum.Counts.Devices,
		QuotaVehicles:      sum.QuotaUtilization.Vehicles,
		QuotaDevices:       sum.QuotaUtilization.Devices,
		QuotaSeats:         sum.QuotaUtilization.Seats,
		Now:                time.Now().UTC(),
	}

	if h.deps.Billing != nil {
		if sub, err := h.deps.Billing.GetSubscription(r.Context(), tid); err == nil {
			in.SubscriptionStatus = sub.Status
			if sub.TrialEndsAt != "" {
				if t, err := time.Parse(time.RFC3339, sub.TrialEndsAt); err == nil {
					in.TrialEndsAt = &t
				}
			}
		}
	}
	if h.deps.Reliability != nil {
		if rel, err := h.deps.Reliability.Summary(r.Context(), tid); err == nil {
			in.Online = rel.Online
			in.Stale = rel.Stale
			in.Offline = rel.Offline
		}
	}
	if n, err := h.deps.PlatformTenants.PendingDLQCount(r.Context(), tid); err == nil {
		in.PendingDLQ = n
	}
	if last, err := h.deps.PlatformTenants.LastDeviceMessageAt(r.Context(), tid); err == nil {
		in.LastMessageAt = last
	}

	httpx.WriteJSON(w, http.StatusOK, platformcontrol.EvaluateTenantHealth(in))
}

func (h *Handler) platformGetTenantUsers(w http.ResponseWriter, r *http.Request) {
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Catalog.ListOrgUsers(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []catalog.OrgUser{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) platformGetTenantReliability(w http.ResponseWriter, r *http.Request) {
	if h.deps.Reliability == nil {
		httpx.WriteError(w, apperr.Internal("reliability unavailable", nil))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sum, err := h.deps.Reliability.Summary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sum)
}

func (h *Handler) platformGetTenantAudit(w http.ResponseWriter, r *http.Request) {
	if h.deps.PlatformTenants == nil {
		httpx.WriteError(w, apperr.Internal("platform tenants unavailable", nil))
		return
	}
	tid := strings.TrimSpace(r.PathValue("tenantId"))
	if err := h.ensurePlatformTenant(r, tid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	f := platformcontrol.AuditListFilter{
		Action: q.Get("action"),
		Actor:  q.Get("actor"),
		Entity: q.Get("entity"),
		Params: platformPaging(r),
	}
	from, to := parseRange(r)
	if !from.IsZero() {
		f.From = &from
	}
	if !to.IsZero() {
		f.To = &to
	}
	res, err := h.deps.PlatformTenants.ListAudit(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ensurePlatformTenant(r *http.Request, tenantID string) error {
	if tenantID == "" {
		return apperr.NotFound("tenant")
	}
	if h.deps.PlatformTenants == nil {
		return nil
	}
	_, err := h.deps.PlatformTenants.Get(r.Context(), tenantID)
	return err
}

func platformPaging(r *http.Request) paging.Params {
	p := paging.Params{Page: 1, PageSize: paging.DefaultPageSize}
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			p.Page = n
		}
	}
	if v := r.URL.Query().Get("pageSize"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			p.PageSize = n
		}
	}
	return p.Normalize()
}
