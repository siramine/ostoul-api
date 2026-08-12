package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/compliancefiling"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) complianceFilingsSvc(w http.ResponseWriter) compliancefiling.Service {
	if h.deps.ComplianceFilings == nil {
		httpx.WriteError(w, apperr.Unavailable("compliance filings unavailable"))
		return nil
	}
	return h.deps.ComplianceFilings
}

func (h *Handler) listComplianceFilings(w http.ResponseWriter, r *http.Request) {
	svc := h.complianceFilingsSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.List(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createComplianceFiling(w http.ResponseWriter, r *http.Request) {
	svc := h.complianceFilingsSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in compliancefiling.CreateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := svc.Create(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "compliance.filing.create", f.ID)
	httpx.WriteJSON(w, http.StatusCreated, f)
}

func (h *Handler) packageComplianceFiling(w http.ResponseWriter, r *http.Request) {
	svc := h.complianceFilingsSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := svc.Package(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "compliance.filing.package", f.ID)
	httpx.WriteJSON(w, http.StatusOK, f)
}

func (h *Handler) submitComplianceFiling(w http.ResponseWriter, r *http.Request) {
	svc := h.complianceFilingsSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in compliancefiling.SubmitInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := svc.Submit(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "compliance.filing.submit", f.ID)
	httpx.WriteJSON(w, http.StatusOK, f)
}

func (h *Handler) archiveComplianceFiling(w http.ResponseWriter, r *http.Request) {
	svc := h.complianceFilingsSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := svc.Archive(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "compliance.filing.archive", f.ID)
	httpx.WriteJSON(w, http.StatusOK, f)
}

func (h *Handler) downloadComplianceFiling(w http.ResponseWriter, r *http.Request) {
	svc := h.complianceFilingsSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	fileName, content, err := svc.Download(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if fileName == "" {
		fileName = "jurisdiction-mileage-package.csv"
	}
	ct := "text/csv"
	if strings.HasSuffix(strings.ToLower(fileName), ".json") {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", `attachment; filename="`+fileName+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}
