package v1

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/fieldservice"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireFieldService(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementFieldService)
}

func (h *Handler) fieldServiceSvc(w http.ResponseWriter) fieldservice.Service {
	if h.deps.FieldService == nil {
		httpx.WriteError(w, apperr.Unavailable("field service unavailable"))
		return nil
	}
	return h.deps.FieldService
}

func (h *Handler) listFieldServicePresets(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListPresets(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createFieldServicePreset(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in fieldservice.CreatePresetInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreatePreset(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fieldservice.preset.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getFieldServicePreset(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetPreset(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchFieldServicePreset(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in fieldservice.PatchPresetInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchPreset(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fieldservice.preset.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) createFieldServiceJob(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	var body struct {
		PresetID           string `json:"presetId"`
		Reference          string `json:"reference"`
		CustomerName       string `json:"customerName"`
		CustomerRef        string `json:"customerRef"`
		Priority           string `json:"priority"`
		Notes              string `json:"notes"`
		VehicleID          string `json:"vehicleId"`
		DriverID           string `json:"driverId"`
		AssetID            string `json:"assetId"`
		BranchID           string `json:"branchId"`
		ScheduledStart     string `json:"scheduledStart"`
		ScheduledEnd       string `json:"scheduledEnd"`
		SLADueAt           string `json:"slaDueAt"`
		ServiceWindowStart string `json:"serviceWindowStart"`
		ServiceWindowEnd   string `json:"serviceWindowEnd"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateJob(r.Context(), tid, fieldservice.CreateJobInput{
		PresetID:           body.PresetID,
		Reference:          body.Reference,
		CustomerName:       body.CustomerName,
		CustomerRef:        body.CustomerRef,
		Priority:           body.Priority,
		Notes:              body.Notes,
		VehicleID:          body.VehicleID,
		DriverID:           body.DriverID,
		AssetID:            body.AssetID,
		BranchID:           body.BranchID,
		ScheduledStart:     parseOptTime(body.ScheduledStart),
		ScheduledEnd:       parseOptTime(body.ScheduledEnd),
		SLADueAt:           parseOptTime(body.SLADueAt),
		ServiceWindowStart: parseOptTime(body.ServiceWindowStart),
		ServiceWindowEnd:   parseOptTime(body.ServiceWindowEnd),
		CreatedBy:          p.UserID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fieldservice.job.create", out.Job.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) fieldServiceBoard(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	var day time.Time
	if ds := strings.TrimSpace(q.Get("date")); ds != "" {
		day, err = time.Parse("2006-01-02", ds)
		if err != nil {
			httpx.WriteError(w, apperr.Validation("date must be YYYY-MM-DD", apperr.FieldIssue{Field: "date", Issue: "invalid"}))
			return
		}
	}
	items, err := svc.Board(r.Context(), tid, fieldservice.BoardOpts{
		Date:     day,
		BranchID: q.Get("branchId"),
		SLA:      q.Get("sla"),
		Status:   q.Get("status"),
		Priority: q.Get("priority"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createFieldServiceTrackingLink(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	jobID := r.PathValue("id")
	var body struct {
		VisibilityHours    int        `json:"visibilityHours"`
		LocationPrecisionM int        `json:"locationPrecisionM"`
		ShowPOD            *bool      `json:"showPod"`
		ShowVehicleApprox  *bool      `json:"showVehicleApprox"`
		Label              string     `json:"label"`
		ExpiresAt          *time.Time `json:"expiresAt"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
		if actor == "" {
			actor = p.Email
		}
	}
	link, err := svc.CreateCustomerTrackingLink(r.Context(), tid, jobID, actor, trackinglinks.CreateInput{
		VisibilityHours:    body.VisibilityHours,
		LocationPrecisionM: body.LocationPrecisionM,
		ShowPOD:            body.ShowPOD,
		ShowVehicleApprox:  body.ShowVehicleApprox,
		Label:              body.Label,
		ExpiresAt:          body.ExpiresAt,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fieldservice.tracking_link.create", link.ID)
	httpx.WriteJSON(w, http.StatusCreated, link)
}

func (h *Handler) fieldServiceProofPack(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	jobID := r.PathValue("id")
	templateID := strings.TrimSpace(r.URL.Query().Get("templateId"))
	pack, err := svc.BuildProofPack(r.Context(), tid, jobID, templateID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "pdf" {
		// Extract summary.pdf from the zip for callers that only want the PDF sheet.
		pdf, ok := extractZipNamed(pack.Body, "summary.pdf")
		if !ok {
			httpx.WriteError(w, apperr.Internal("proof pack pdf missing", nil))
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="proof-pack-`+jobID+`.pdf"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pdf)
		return
	}
	w.Header().Set("Content-Type", pack.ContentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+pack.Filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pack.Body)
}

func (h *Handler) fieldServiceSLAReport(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	from, to := parseFromTo(r)
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		to = time.Now().UTC()
		from = to.AddDate(0, 0, -7)
	}
	if !to.After(from) {
		httpx.WriteError(w, apperr.Validation("to must be after from", apperr.FieldIssue{Field: "to", Issue: "invalid"}))
		return
	}
	out, err := svc.SLAReport(r.Context(), tid, fieldservice.SLAReportOpts{From: from, To: to})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listProofPackTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListProofPackTemplates(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createProofPackTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in fieldservice.CreateProofPackTemplateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateProofPackTemplate(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fieldservice.proof_pack_template.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchProofPackTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in fieldservice.PatchProofPackTemplateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchProofPackTemplate(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fieldservice.proof_pack_template.update", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteProofPackTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireFieldService(w, r) {
		return
	}
	svc := h.fieldServiceSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteProofPackTemplate(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fieldservice.proof_pack_template.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func extractZipNamed(zipBody []byte, name string) ([]byte, bool) {
	zr, err := zip.NewReader(bytes.NewReader(zipBody), int64(len(zipBody)))
	if err != nil {
		return nil, false
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, false
		}
		return data, true
	}
	return nil, false
}
