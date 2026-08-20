package v1

import (
	"net/http"
	"strconv"

	"github.com/ostoul/ostoul-api/internal/complianceworkspace"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) complianceWorkspaceSvc(w http.ResponseWriter) complianceworkspace.Service {
	if h.deps.ComplianceWorkspace == nil {
		httpx.WriteError(w, apperr.Unavailable("compliance workspace unavailable"))
		return nil
	}
	return h.deps.ComplianceWorkspace
}

func (h *Handler) complianceWorkspaceSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.complianceWorkspaceSvc(w)
	if svc == nil {
		return
	}
	out, err := svc.Summary(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) complianceWorkspaceExpiring(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.complianceWorkspaceSvc(w)
	if svc == nil {
		return
	}
	opts := complianceworkspace.ExpiringOpts{
		BranchID: r.URL.Query().Get("branchId"),
	}
	if d := r.URL.Query().Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > 365 {
			httpx.WriteError(w, apperr.Validation("days must be 1–365"))
			return
		}
		opts.Days = n
	}
	out, err := svc.Expiring(r.Context(), tid, opts)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) complianceWorkspaceDQF(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.complianceWorkspaceSvc(w)
	if svc == nil {
		return
	}
	out, err := svc.QualificationFile(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) complianceWorkspaceInspectionReadiness(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.complianceWorkspaceSvc(w)
	if svc == nil {
		return
	}
	opts := complianceworkspace.InspectionOpts{VehicleID: r.URL.Query().Get("vehicleId")}
	out, err := svc.InspectionReadiness(r.Context(), tid, opts)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
