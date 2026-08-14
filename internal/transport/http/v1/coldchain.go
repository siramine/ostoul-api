package v1

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireColdChain(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementColdChain)
}

func (h *Handler) coldChainSeries(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	from, to := parseFromTo(r)
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		to = time.Now().UTC()
		from = to.Add(-24 * time.Hour)
	}
	out, err := h.deps.ColdChain.Series(r.Context(), tid, coldchain.SeriesOpts{
		VehicleID: r.URL.Query().Get("vehicleId"),
		Channel:   r.URL.Query().Get("channel"),
		From:      from,
		To:        to,
		Bucket:    r.URL.Query().Get("bucket"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) coldChainLive(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	out, err := h.deps.ColdChain.Live(r.Context(), tid, r.URL.Query().Get("vehicleId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listColdChainChannels(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	items, err := h.deps.ColdChain.ListChannels(r.Context(), tid, r.URL.Query().Get("vehicleId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createColdChainChannel(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	var in coldchain.CreateChannelInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json", apperr.FieldIssue{Field: "body", Issue: "invalid"}))
		return
	}
	out, err := h.deps.ColdChain.CreateChannel(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.channel.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) patchColdChainChannel(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	var in coldchain.PatchChannelInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json", apperr.FieldIssue{Field: "body", Issue: "invalid"}))
		return
	}
	out, err := h.deps.ColdChain.PatchChannel(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.channel.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getColdChainThreshold(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	channelID := r.URL.Query().Get("channelId")
	if channelID == "" {
		httpx.WriteError(w, apperr.Validation("channelId required", apperr.FieldIssue{Field: "channelId", Issue: "required"}))
		return
	}
	out, err := h.deps.ColdChain.GetThreshold(r.Context(), tid, channelID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) putColdChainThreshold(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	var in coldchain.PutThresholdInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json", apperr.FieldIssue{Field: "body", Issue: "invalid"}))
		return
	}
	out, err := h.deps.ColdChain.PutThreshold(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.threshold.put", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listColdChainExcursions(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	from, to := parseFromTo(r)
	items, err := h.deps.ColdChain.ListExcursions(r.Context(), tid, coldchain.ListExcursionsOpts{
		VehicleID: r.URL.Query().Get("vehicleId"),
		From:      from,
		To:        to,
		Status:    r.URL.Query().Get("status"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) ackColdChainExcursion(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	uid := principalUserID(r)
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	out, err := h.deps.ColdChain.AckExcursion(r.Context(), tid, r.PathValue("id"), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.excursion.ack", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listColdChainShipmentProfiles(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	q := r.URL.Query()
	items, err := h.deps.ColdChain.ListShipmentProfiles(r.Context(), tid, coldchain.ListShipmentProfilesOpts{
		JobID:     q.Get("jobId"),
		Templates: q.Get("templates") == "1" || strings.EqualFold(q.Get("templates"), "true"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createColdChainShipmentProfile(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	var in coldchain.CreateShipmentProfileInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json", apperr.FieldIssue{Field: "body", Issue: "invalid"}))
		return
	}
	out, err := h.deps.ColdChain.CreateShipmentProfile(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.shipment_profile.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) linkJobColdChainProfile(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	var in coldchain.LinkJobProfileInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json", apperr.FieldIssue{Field: "body", Issue: "invalid"}))
		return
	}
	out, err := h.deps.ColdChain.LinkJobProfile(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.job_profile.link", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getJobColdChain(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	out, err := h.deps.ColdChain.JobColdChain(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) listColdChainCalibrations(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	q := r.URL.Query()
	items, err := h.deps.ColdChain.ListCalibrations(r.Context(), tid, coldchain.ListCalibrationsOpts{
		VehicleID: q.Get("vehicleId"),
		DueOnly:   q.Get("dueOnly") == "1" || strings.EqualFold(q.Get("dueOnly"), "true"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createColdChainCalibration(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	var in coldchain.CreateCalibrationInput
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if h.deps.Storage == nil {
			httpx.WriteError(w, apperr.Unavailable("storage not configured"))
			return
		}
		maxBytes := h.deps.MaxDocumentBytes
		if maxBytes <= 0 {
			maxBytes = 10 << 20
		}
		if err := r.ParseMultipartForm(maxBytes + (1 << 20)); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid multipart form", apperr.FieldIssue{Field: "body", Issue: "parse failed"}))
			return
		}
		vehicleID := strings.TrimSpace(r.FormValue("vehicleId"))
		calAt, _ := time.Parse(time.RFC3339, strings.TrimSpace(r.FormValue("calibratedAt")))
		in = coldchain.CreateCalibrationInput{
			VehicleID:  vehicleID,
			ProbeID:    r.FormValue("probeId"),
			ChannelKey: r.FormValue("channelKey"),
			Notes:      r.FormValue("notes"),
		}
		if !calAt.IsZero() {
			in.CalibratedAt = calAt
		}
		if dueRaw := strings.TrimSpace(r.FormValue("dueAt")); dueRaw != "" {
			if due, err := time.Parse(time.RFC3339, dueRaw); err == nil {
				in.DueAt = &due
			}
		}
		file, header, err := r.FormFile("certificate")
		if err == nil {
			defer file.Close()
			if header.Size > maxBytes {
				httpx.WriteError(w, apperr.Validation("file too large", apperr.FieldIssue{Field: "certificate", Issue: "too large"}))
				return
			}
			mime := header.Header.Get("Content-Type")
			if mime == "" {
				mime = "application/octet-stream"
			}
			key := storage.ObjectKey(tid, "coldchain", vehicleID, "calibration", header.Filename)
			if err := h.deps.Storage.Put(r.Context(), key, file, header.Size, mime); err != nil {
				httpx.WriteError(w, err)
				return
			}
			in.CertificateObjectKey = key
			in.CertificateName = header.Filename
		}
	} else {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid json", apperr.FieldIssue{Field: "body", Issue: "invalid"}))
			return
		}
	}
	out, err := h.deps.ColdChain.CreateCalibration(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.calibration.create", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) patchColdChainCalibration(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	var in coldchain.PatchCalibrationInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json", apperr.FieldIssue{Field: "body", Issue: "invalid"}))
		return
	}
	out, err := h.deps.ColdChain.PatchCalibration(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "coldchain.calibration.patch", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) downloadColdChainCalibrationCert(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	c, err := h.deps.ColdChain.GetCalibration(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(c.CertificateObjectKey) == "" {
		httpx.WriteError(w, apperr.NotFound("certificate"))
		return
	}
	obj, err := h.deps.Storage.Get(r.Context(), c.CertificateObjectKey)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer obj.Body.Close()
	name := c.CertificateName
	if name == "" {
		name = "calibration-certificate"
	}
	ctype := obj.ContentType
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) coldChainComplianceReport(w http.ResponseWriter, r *http.Request) {
	if !h.requireColdChain(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.ColdChain == nil {
		httpx.WriteError(w, apperr.Unavailable("cold-chain unavailable"))
		return
	}
	from, to := parseFromTo(r)
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		to = time.Now().UTC()
		from = to.Add(-7 * 24 * time.Hour)
	}
	persist := wantsCSV(r) || r.URL.Query().Get("persist") == "1" || strings.EqualFold(r.URL.Query().Get("persist"), "true")
	format := "json"
	if wantsCSV(r) {
		format = "csv"
	}
	out, err := h.deps.ColdChain.ComplianceReport(r.Context(), tid, coldchain.ComplianceReportOpts{
		VehicleID: r.URL.Query().Get("vehicleId"),
		From:      from,
		To:        to,
		CreatedBy: principalUserID(r),
		Format:    format,
		Persist:   persist,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if wantsCSV(r) {
		h.recordAudit(r, tid, "coldchain.compliance.export", out.ExportID)
		writeColdChainComplianceCSV(w, out)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func writeColdChainComplianceCSV(w http.ResponseWriter, report coldchain.ComplianceReport) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="coldchain-compliance.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"rowType", "id", "vehicleId", "channelKey", "status",
		"startedAt", "endedAt", "minObserved", "maxObserved", "thresholdMin", "thresholdMax",
		"probeId", "calibratedAt", "dueAt", "hasCertificate", "notes",
	})
	fmtFloat := func(p *float64) string {
		if p == nil {
			return ""
		}
		return strconv.FormatFloat(*p, 'f', -1, 64)
	}
	fmtTime := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	fmtOptTime := func(t *time.Time) string {
		if t == nil || t.IsZero() {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	for _, e := range report.Excursions {
		_ = cw.Write([]string{
			"excursion", e.ID, e.VehicleID, e.ChannelKey, e.Status,
			fmtTime(e.StartedAt), fmtOptTime(e.EndedAt),
			fmtFloat(e.MinObserved), fmtFloat(e.MaxObserved),
			fmtFloat(e.ThresholdMin), fmtFloat(e.ThresholdMax),
			"", "", "", "", "",
		})
	}
	for _, c := range report.Calibrations {
		_ = cw.Write([]string{
			"calibration", c.ID, c.VehicleID, c.ChannelKey, "",
			"", "", "", "", "", "",
			c.ProbeID, fmtTime(c.CalibratedAt), fmtOptTime(c.DueAt),
			strconv.FormatBool(c.HasCertificate), c.Notes,
		})
	}
	cw.Flush()
}
