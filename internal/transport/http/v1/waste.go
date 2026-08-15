package v1

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireWaste(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementWaste)
}

func (h *Handler) wasteSvc(w http.ResponseWriter) waste.Service {
	if h.deps.Waste == nil {
		httpx.WriteError(w, apperr.Unavailable("waste unavailable"))
		return nil
	}
	return h.deps.Waste
}

// assertWasteDriverRunAccess lets dispatchers/admins mutate any run; Drivers only their assigned run.
func (h *Handler) assertWasteDriverRunAccess(r *http.Request, run waste.Run) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return apperr.Unauthorized("")
	}
	if auth.HasPermission(p.Roles, auth.PermWrite) {
		return nil
	}
	drv := strings.TrimSpace(p.DriverID)
	if drv == "" {
		drv = strings.TrimSpace(h.actorDriverID(r))
	}
	if drv == "" {
		return apperr.Forbidden("driver profile required")
	}
	if run.DriverID != "" && run.DriverID != drv {
		return apperr.Forbidden("run not assigned to this driver")
	}
	return nil
}

func (h *Handler) listWasteContracts(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListContracts(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createWasteContract(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.CreateContractInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateContract(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.contract.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getWasteContract(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetContract(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchWasteContract(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchContractInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchContract(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.contract.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listWasteRoutes(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := waste.RouteListFilter{ContractID: strings.TrimSpace(r.URL.Query().Get("contractId"))}
	if v := strings.TrimSpace(r.URL.Query().Get("active")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			httpx.WriteError(w, apperr.Validation("invalid active", apperr.FieldIssue{Field: "active", Issue: "boolean"}))
			return
		}
		f.Active = &b
	}
	items, err := svc.ListRoutes(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createWasteRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.CreateRouteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateRoute(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.route.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getWasteRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetRoute(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchWasteRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchRouteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchRoute(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.route.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listWasteRouteStops(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ListStops(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createWasteRouteStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.CreateStopInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CreateStop(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) reorderWasteRouteStops(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.ReorderStopsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ReorderStops(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stops.reorder", r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) patchWasteStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchStopInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchStop(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) deleteWasteStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteStop(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) generateWasteRuns(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.GenerateRunsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.GenerateRuns(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.runs.generate", in.Date)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listWasteRuns(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := waste.RunListFilter{
		Date:     strings.TrimSpace(r.URL.Query().Get("date")),
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		RouteID:  strings.TrimSpace(r.URL.Query().Get("routeId")),
		DriverID: strings.TrimSpace(r.URL.Query().Get("driverId")),
	}
	items, err := svc.ListRuns(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.PatchRunInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.PatchRun(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.run.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) startWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.StartRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.run.start", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) completeWasteRun(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.CompleteRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.run.complete", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) wasteRunProgress(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := svc.GetRunProgress(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) serviceWasteRunStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	runID := r.PathValue("id")
	stopID := r.PathValue("stopId")
	run, err := svc.GetRun(r.Context(), tid, runID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertWasteDriverRunAccess(r, run); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.ServiceStopInput
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		maxBytes := h.deps.MaxImageBytes
		if maxBytes <= 0 {
			maxBytes = 5 << 20
		}
		if err := r.ParseMultipartForm(maxBytes * 2); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid multipart form"))
			return
		}
		in.Method = r.FormValue("method")
		in.Notes = r.FormValue("notes")
		if latStr := strings.TrimSpace(r.FormValue("lat")); latStr != "" {
			if v, err := strconv.ParseFloat(latStr, 64); err == nil {
				in.Lat = &v
			}
		}
		if lngStr := strings.TrimSpace(r.FormValue("lng")); lngStr != "" {
			if v, err := strconv.ParseFloat(lngStr, 64); err == nil {
				in.Lng = &v
			}
		}
		if f, hdr, err := r.FormFile("photo"); err == nil {
			defer f.Close()
			if h.deps.Storage == nil {
				httpx.WriteError(w, apperr.Unavailable("storage not configured"))
				return
			}
			key := storage.ObjectKey(tid, "waste", runID+"_"+stopID, "evidence", hdr.Filename)
			fileCT := hdr.Header.Get("Content-Type")
			if err := h.deps.Storage.Put(r.Context(), key, f, hdr.Size, fileCT); err != nil {
				httpx.WriteError(w, err)
				return
			}
			in.EvidenceObjectKey = key
		}
	} else if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid json"))
			return
		}
	}
	if strings.TrimSpace(in.Method) == "" {
		in.Method = waste.VerifyDriverConfirm
	}
	out, err := svc.ServiceStop(r.Context(), tid, runID, stopID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.service", runID+":"+stopID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getWasteStopEvidence(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	key, err := svc.StopEvidenceObjectKey(r.Context(), tid, r.PathValue("id"), r.PathValue("stopId"))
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
	if obj.ContentType != "" {
		w.Header().Set("Content-Type", obj.ContentType)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Content-Disposition", `inline; filename="waste-evidence"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) wasteCompletionReport(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	opts := waste.CompletionReportOpts{
		ContractID: strings.TrimSpace(r.URL.Query().Get("contractId")),
		From:       strings.TrimSpace(r.URL.Query().Get("from")),
		To:         strings.TrimSpace(r.URL.Query().Get("to")),
	}
	report, err := svc.CompletionReport(r.Context(), tid, opts)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.report.completion", opts.ContractID)
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "pdf" {
		pdf := waste.BuildCompletionPDF(report)
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="waste-completion.pdf"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pdf)
		return
	}
	if wantsCSV(r) || format == "csv" {
		writeWasteCompletionCSV(w, report)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, report)
}

func writeWasteCompletionCSV(w http.ResponseWriter, report waste.CompletionReport) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="waste-completion.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"contractId", "contractName", "from", "to",
		"runId", "runDate", "routeId", "routeName",
		"stopId", "stopName", "seq", "status", "verifyMethod",
		"hasEvidence", "missReason",
	})
	for _, row := range report.Items {
		hasEv := "false"
		if row.EvidenceObjectKey != "" {
			hasEv = "true"
		}
		_ = cw.Write([]string{
			report.ContractID, report.ContractName, report.From, report.To,
			row.RunID, row.RunDate, row.RouteID, row.RouteName,
			row.StopID, row.StopName, strconv.Itoa(row.Seq), row.Status, row.VerifyMethod,
			hasEv, row.MissReason,
		})
	}
	cw.Flush()
}

func (h *Handler) skipWasteRunStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	runID := r.PathValue("id")
	run, err := svc.GetRun(r.Context(), tid, runID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertWasteDriverRunAccess(r, run); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in waste.SkipStopInput
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid json"))
			return
		}
	}
	out, err := svc.SkipStop(r.Context(), tid, runID, r.PathValue("stopId"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "waste.stop.skip", runID+":"+r.PathValue("stopId"))
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listWasteMisses(w http.ResponseWriter, r *http.Request) {
	if !h.requireWaste(w, r) {
		return
	}
	svc := h.wasteSvc(w)
	if svc == nil {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := waste.MissListFilter{
		Date:     strings.TrimSpace(r.URL.Query().Get("date")),
		RouteID:  strings.TrimSpace(r.URL.Query().Get("routeId")),
		RunID:    strings.TrimSpace(r.URL.Query().Get("runId")),
		Contract: strings.TrimSpace(r.URL.Query().Get("contractId")),
	}
	items, err := svc.ListMisses(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []waste.Miss{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
