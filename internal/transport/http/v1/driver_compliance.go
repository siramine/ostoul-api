package v1

import (
	"io"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/drivercompliance"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireDriverCompliance(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementDriverCompliance)
}

func (h *Handler) driverComplianceSvc(w http.ResponseWriter) drivercompliance.Service {
	if h.deps.DriverCompliance == nil {
		httpx.WriteError(w, apperr.Unavailable("driver compliance unavailable"))
		return nil
	}
	return h.deps.DriverCompliance
}

func (h *Handler) listDriverDocuments(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListDocuments(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDriverDocument(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	driverID := r.PathValue("id")
	ct := r.Header.Get("Content-Type")
	var in drivercompliance.CreateDocumentInput
	if strings.HasPrefix(ct, "multipart/form-data") {
		if h.deps.Storage == nil {
			httpx.WriteError(w, apperr.Unavailable("storage not configured"))
			return
		}
		maxBytes := h.deps.MaxDocumentBytes
		if maxBytes <= 0 {
			maxBytes = 10 << 20
		}
		file, header, err := parseUpload(r, "file", maxBytes)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		defer file.Close()
		mime := header.Header.Get("Content-Type")
		if mime == "" {
			mime = "application/octet-stream"
		}
		key := storage.ObjectKey(tid, "driver", driverID, "doc", header.Filename)
		if err := h.deps.Storage.Put(r.Context(), key, file, header.Size, mime); err != nil {
			httpx.WriteError(w, err)
			return
		}
		in = drivercompliance.CreateDocumentInput{
			Kind: r.FormValue("kind"), Label: r.FormValue("label"), Expiry: r.FormValue("expiry"),
			StorageKey: key, OriginalName: header.Filename, MimeType: mime, SizeBytes: header.Size,
			Notes: r.FormValue("notes"),
		}
		if in.Label == "" {
			in.Label = header.Filename
		}
	} else {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	item, err := svc.CreateDocument(r.Context(), tid, driverID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.document.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) deleteDriverDocument(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteDocument(r.Context(), tid, r.PathValue("id"), r.PathValue("docId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.document.delete", r.PathValue("docId"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) downloadDriverDocument(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	doc, err := svc.GetDocument(r.Context(), tid, r.PathValue("id"), r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if doc.StorageKey == "" {
		httpx.WriteError(w, apperr.NotFound("document file"))
		return
	}
	obj, err := h.deps.Storage.Get(r.Context(), doc.StorageKey)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer obj.Body.Close()
	if doc.MimeType != "" {
		w.Header().Set("Content-Type", doc.MimeType)
	} else if obj.ContentType != "" {
		w.Header().Set("Content-Type", obj.ContentType)
	}
	if doc.OriginalName != "" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+doc.OriginalName+`"`)
	}
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) listDriverTraining(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListTraining(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDriverTraining(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	var in drivercompliance.CreateTrainingInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateTraining(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.training.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchDriverTraining(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	var in drivercompliance.PatchTrainingInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchTraining(r.Context(), tid, r.PathValue("id"), r.PathValue("trainingId"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.training.update", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteDriverTraining(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteTraining(r.Context(), tid, r.PathValue("id"), r.PathValue("trainingId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.training.delete", r.PathValue("trainingId"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listDriverIncidents(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListIncidents(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDriverIncident(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	var in drivercompliance.CreateIncidentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateIncident(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.incident.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchDriverIncident(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	var in drivercompliance.PatchIncidentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchIncident(r.Context(), tid, r.PathValue("id"), r.PathValue("incidentId"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.incident.update", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteDriverIncident(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteIncident(r.Context(), tid, r.PathValue("id"), r.PathValue("incidentId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.incident.delete", r.PathValue("incidentId"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getDriverReminders(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetReminderSettings(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchDriverReminders(w http.ResponseWriter, r *http.Request) {
	if !h.requireDriverCompliance(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermDriversWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.driverComplianceSvc(w)
	if svc == nil {
		return
	}
	var in drivercompliance.PatchReminderInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchReminderSettings(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "driver.reminder.update", tid)
	httpx.WriteJSON(w, http.StatusOK, item)
}
