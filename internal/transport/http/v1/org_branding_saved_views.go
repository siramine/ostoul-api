package v1

import (
	"net/http"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/savedviews"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) putOrgLogo(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOrgBranding) {
		return
	}
	if h.deps.Storage == nil || h.deps.Orgs == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	maxBytes := h.deps.MaxImageBytes
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	file, header, err := parseUpload(r, "file", maxBytes)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer file.Close()

	ct := header.Header.Get("Content-Type")
	if ct == "" || ct == "application/octet-stream" {
		ct = sniffImageType(header.Filename)
	}
	if !allowedImageTypes[ct] {
		httpx.WriteError(w, apperr.Validation("logo must be jpeg, png, or webp",
			apperr.FieldIssue{Field: "file", Issue: "invalid content type"}))
		return
	}

	existing, err := h.deps.Orgs.GetOrg(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	key := storage.ObjectKey(tid, "org", tid, "logo", header.Filename)
	if err := h.deps.Storage.Put(r.Context(), key, file, header.Size, ct); err != nil {
		httpx.WriteError(w, err)
		return
	}
	org, err := h.deps.Orgs.SetLogoKey(r.Context(), tid, key)
	if err != nil {
		_ = h.deps.Storage.Delete(r.Context(), key)
		httpx.WriteError(w, err)
		return
	}
	if existing.LogoKey != "" && existing.LogoKey != key {
		_ = h.deps.Storage.Delete(r.Context(), existing.LogoKey)
	}
	h.recordAudit(r, tid, "org.logo.upload", tid)
	httpx.WriteJSON(w, http.StatusOK, org)
}

func (h *Handler) deleteOrgLogo(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOrgBranding) {
		return
	}
	if h.deps.Orgs == nil {
		httpx.WriteError(w, apperr.Unavailable("organization profile unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	existing, err := h.deps.Orgs.GetOrg(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	org, err := h.deps.Orgs.SetLogoKey(r.Context(), tid, "")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if existing.LogoKey != "" && h.deps.Storage != nil {
		_ = h.deps.Storage.Delete(r.Context(), existing.LogoKey)
	}
	h.recordAudit(r, tid, "org.logo.delete", tid)
	httpx.WriteJSON(w, http.StatusOK, org)
}

func (h *Handler) getOrgLogo(w http.ResponseWriter, r *http.Request) {
	if h.deps.Storage == nil || h.deps.Orgs == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	org, err := h.deps.Orgs.GetOrg(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if org.LogoKey == "" {
		httpx.WriteError(w, apperr.NotFound("logo"))
		return
	}
	h.streamBlob(w, r, org.LogoKey, "", "inline")
}

func (h *Handler) listSavedViews(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSavedViews) {
		return
	}
	if h.deps.SavedViews == nil {
		httpx.WriteError(w, apperr.Unavailable("saved views unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, ok := auth.FromContext(r.Context())
	if !ok || p.UserID == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	items, err := h.deps.SavedViews.List(r.Context(), tid, p.UserID, r.URL.Query().Get("view"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSavedView(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSavedViews) {
		return
	}
	if h.deps.SavedViews == nil {
		httpx.WriteError(w, apperr.Unavailable("saved views unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, ok := auth.FromContext(r.Context())
	if !ok || p.UserID == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body savedviews.CreateInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.SavedViews.Create(r.Context(), tid, p.UserID, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "saved_view.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) patchSavedView(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSavedViews) {
		return
	}
	if h.deps.SavedViews == nil {
		httpx.WriteError(w, apperr.Unavailable("saved views unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, ok := auth.FromContext(r.Context())
	if !ok || p.UserID == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	var body savedviews.PatchInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.SavedViews.Patch(r.Context(), tid, p.UserID, r.PathValue("id"), body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "saved_view.update", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) deleteSavedView(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSavedViews) {
		return
	}
	if h.deps.SavedViews == nil {
		httpx.WriteError(w, apperr.Unavailable("saved views unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, ok := auth.FromContext(r.Context())
	if !ok || p.UserID == "" {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	id := r.PathValue("id")
	if err := h.deps.SavedViews.Delete(r.Context(), tid, p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "saved_view.delete", id)
	w.WriteHeader(http.StatusNoContent)
}
