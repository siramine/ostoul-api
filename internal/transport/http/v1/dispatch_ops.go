package v1

import (
	"encoding/csv"
	"io"
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/dispatchops"
	dispatchopspg "github.com/ostoul/ostoul-api/internal/dispatchops/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireDispatchOps(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementDispatchOps)
}

func (h *Handler) dispatchOpsSvc(w http.ResponseWriter) dispatchops.Service {
	if h.deps.DispatchOps == nil {
		httpx.WriteError(w, apperr.Unavailable("dispatch ops unavailable"))
		return nil
	}
	return h.deps.DispatchOps
}

func (h *Handler) listJobTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListTemplates(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createJobTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var in dispatchops.CreateTemplateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateTemplate(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.template.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchJobTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var in dispatchops.PatchTemplateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchTemplate(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.template.update", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteJobTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteTemplate(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.template.delete", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) materializeJobTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var in dispatchops.MaterializeInput
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	p, _ := auth.FromContext(r.Context())
	in.CreatedBy = p.UserID
	job, err := svc.MaterializeTemplate(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.template.materialize", job.ID)
	httpx.WriteJSON(w, http.StatusCreated, job)
}

func (h *Handler) listJobSchedules(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListSchedules(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createJobSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var in dispatchops.CreateScheduleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateSchedule(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.schedule.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchJobSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var in dispatchops.PatchScheduleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchSchedule(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.schedule.update", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteJobSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteSchedule(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.schedule.delete", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listFailureReasons(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListFailureReasons(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createFailureReason(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var in dispatchops.CreateFailureReasonInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateFailureReason(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.failure_reason.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchFailureReason(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var in dispatchops.PatchFailureReasonInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchFailureReason(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.failure_reason.update", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteFailureReason(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteFailureReason(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.failure_reason.delete", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) importJobsCSV(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatchOps(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermJobsWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.dispatchOpsSvc(w)
	if svc == nil {
		return
	}
	var body io.Reader = r.Body
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		file, _, err := parseUpload(r, "file", 5<<20)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		defer file.Close()
		body = file
	}
	headers := dispatchopspg.CSVHeaders()
	reader := csv.NewReader(body)
	reader.TrimLeadingSpace = true
	first, err := reader.Read()
	if err != nil {
		httpx.WriteError(w, apperr.Validation("CSV header required"))
		return
	}
	if len(first) != len(headers) {
		httpx.WriteError(w, apperr.Validation("invalid CSV header"))
		return
	}
	for i, hname := range headers {
		if strings.TrimSpace(first[i]) != hname {
			httpx.WriteError(w, apperr.Validation("invalid CSV header"))
			return
		}
	}
	rows := make([]map[string]string, 0)
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			httpx.WriteError(w, apperr.Validation(err.Error()))
			return
		}
		if len(rec) != len(headers) {
			continue
		}
		row := map[string]string{}
		empty := true
		for i, hname := range headers {
			row[hname] = strings.TrimSpace(rec[i])
			empty = empty && row[hname] == ""
		}
		if !empty {
			rows = append(rows, row)
		}
	}
	p, _ := auth.FromContext(r.Context())
	res, err := svc.ImportJobsCSV(r.Context(), tid, p.UserID, rows)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.import", tid)
	httpx.WriteJSON(w, http.StatusOK, res)
}

// wrap setJobStatus to accept failureReasonCode when DispatchOps available.
func (h *Handler) setJobStatusWithOps(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	j0, err := h.deps.Dispatch.GetJob(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j0); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Status            string `json:"status"`
		Reason            string `json:"reason"`
		FailureReasonCode string `json:"failureReasonCode"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.Status == dispatch.StatusFailed && body.FailureReasonCode != "" && h.deps.DispatchOps != nil {
		if err := h.deps.DispatchOps.ValidateFailureReason(r.Context(), tid, body.FailureReasonCode); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if !h.claimHTTPIdempotency(w, r, "http:job-status") {
		return
	}
	j, err := h.deps.Dispatch.SetJobStatusWithFailure(r.Context(), tid, r.PathValue("id"), body.Status, body.Reason, body.FailureReasonCode, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.status", j.ID)
	httpx.WriteJSON(w, http.StatusOK, j)
}
