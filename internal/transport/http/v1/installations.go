package v1

import (
	"io"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/installations"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireInstall(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementInstallWorkflow)
}

func (h *Handler) listInstallations(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	f := installations.ListFilter{
		Status:    strings.TrimSpace(r.URL.Query().Get("status")),
		DeviceID:  strings.TrimSpace(r.URL.Query().Get("deviceId")),
		VehicleID: strings.TrimSpace(r.URL.Query().Get("vehicleId")),
	}
	items, err := h.deps.Installations.List(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createInstallation(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	var in installations.CreateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	sess, err := h.deps.Installations.Create(r.Context(), tid, actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "installation.create", sess.ID)
	httpx.WriteJSON(w, http.StatusCreated, sess)
}

func (h *Handler) getInstallation(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	sess, err := h.deps.Installations.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) startInstallation(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	sess, err := h.deps.Installations.Start(r.Context(), tid, r.PathValue("id"), actor)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "installation.start", sess.ID)
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) updateInstallationStep(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	var in installations.UpdateStepInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	sess, err := h.deps.Installations.UpdateStep(r.Context(), tid, r.PathValue("id"), r.PathValue("step"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "installation.step", sess.ID+":"+r.PathValue("step"))
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) refreshInstallationSignals(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	sess, err := h.deps.Installations.RefreshSignals(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) uploadInstallationPhoto(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	maxBytes := h.deps.MaxImageBytes
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	_ = r.ParseMultipartForm(maxBytes * 2)
	f, hdr, err := r.FormFile("photo")
	if err != nil {
		httpx.WriteError(w, apperr.Validation("photo required", apperr.FieldIssue{Field: "photo", Issue: "required"}))
		return
	}
	defer f.Close()
	key := storage.ObjectKey(tid, "installation", id, "photo", hdr.Filename)
	ct := hdr.Header.Get("Content-Type")
	if err := h.deps.Storage.Put(r.Context(), key, f, hdr.Size, ct); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sess, err := h.deps.Installations.AddPhoto(r.Context(), tid, id, key)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "installation.photo", id)
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) completeInstallation(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	var in installations.CompleteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	sess, err := h.deps.Installations.Complete(r.Context(), tid, r.PathValue("id"), actor, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "installation.complete", sess.ID)
	httpx.WriteJSON(w, http.StatusOK, sess)
}

func (h *Handler) getInstallationReport(w http.ResponseWriter, r *http.Request) {
	if !h.requireInstall(w, r) {
		return
	}
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Installations == nil {
		httpx.WriteError(w, apperr.Unavailable("installations unavailable"))
		return
	}
	key, err := h.deps.Installations.ReportKey(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	obj, err := h.deps.Storage.Get(r.Context(), key)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer obj.Body.Close()
	ct := obj.ContentType
	if ct == "" {
		ct = "text/html; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, obj.Body)
}
