package v1

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireDispatch(w http.ResponseWriter, r *http.Request) bool {
	if !h.requireEntitlement(w, r, billing.EntitlementDispatch) {
		return false
	}
	if h.deps.Dispatch == nil {
		httpx.WriteError(w, apperr.Internal("dispatch unavailable", nil))
		return false
	}
	return true
}

func (h *Handler) actorDriverID(r *http.Request) string {
	p, ok := auth.FromContext(r.Context())
	if !ok || h.deps.Dispatch == nil {
		return ""
	}
	id, _ := h.deps.Dispatch.DriverIDForUser(r.Context(), p.UserID)
	return id
}

func (h *Handler) claimHTTPIdempotency(w http.ResponseWriter, r *http.Request, consumer string) bool {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || h.deps.Idempotency == nil {
		return true
	}
	ok, err := h.deps.Idempotency.Claim(r.Context(), consumer, key)
	if err != nil {
		httpx.WriteError(w, err)
		return false
	}
	if !ok {
		httpx.WriteError(w, apperr.New(apperr.CodeIdempotencyConflict, "duplicate Idempotency-Key", false))
		return false
	}
	return true
}

func (h *Handler) assertJobAccess(r *http.Request, j dispatch.Job) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return apperr.Unauthorized("")
	}
	for _, role := range p.Roles {
		switch auth.NormalizeRole(role) {
		case auth.RoleAdmin, auth.RoleDispatcher, auth.RoleManager, auth.RoleViewer, auth.RoleAPIKeyRead, auth.RoleAPIKeyWrite, auth.RoleAPIKeyAdmin:
			return nil
		}
	}
	// Driver: own jobs only
	for _, role := range p.Roles {
		if auth.NormalizeRole(role) == auth.RoleDriver {
			did := h.actorDriverID(r)
			if did == "" || did != j.DriverID {
				return apperr.Forbidden("driver may only access own jobs")
			}
			return nil
		}
	}
	return nil
}

func parseOptTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t, err = time.Parse("2006-01-02", s)
		if err != nil {
			return nil
		}
	}
	u := t.UTC()
	return &u
}

func (h *Handler) listJobs(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := dispatch.ListFilter{
		Status:    r.URL.Query().Get("status"),
		DriverID:  r.URL.Query().Get("driverId"),
		VehicleID: r.URL.Query().Get("vehicleId"),
	}
	ids, q, apply := h.branchListScope(r)
	if apply {
		if q != "" {
			f.BranchID = q
		} else {
			f.BranchIDs = ids
		}
	} else if q != "" {
		f.BranchID = q
	}
	if ps := r.URL.Query().Get("pageSize"); ps != "" {
		if n, err := strconv.Atoi(ps); err == nil {
			f.Limit = n
		}
	}
	if p := r.URL.Query().Get("page"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 1 && f.Limit > 0 {
			f.Offset = (n - 1) * f.Limit
		}
	}
	items, total, err := h.deps.Dispatch.ListJobs(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": 1, "pageSize": f.Limit})
}

func (h *Handler) listMyJobs(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	did := h.actorDriverID(r)
	if did == "" {
		httpx.WriteError(w, apperr.Validation("user is not linked to a driver"))
		return
	}
	items, err := h.deps.Dispatch.ListJobsForDriver(r.Context(), tid, did)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getJob(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	j, err := h.deps.Dispatch.GetJob(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, j)
}

func (h *Handler) createJob(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	var body struct {
		Reference            string `json:"reference"`
		CustomerName         string `json:"customerName"`
		Priority             string `json:"priority"`
		Notes                string `json:"notes"`
		VehicleID            string `json:"vehicleId"`
		DriverID             string `json:"driverId"`
		AssetID              string `json:"assetId"`
		BranchID             string `json:"branchId"`
		RequiredPayloadKg    float64 `json:"requiredPayloadKg"`
		RequiredLicenseClass string  `json:"requiredLicenseClass"`
		QuotedRevenue        float64 `json:"quotedRevenue"`
		ScheduledStart       string `json:"scheduledStart"`
		ScheduledEnd         string `json:"scheduledEnd"`
		Stops                []struct {
			Kind        string  `json:"kind"`
			SiteID      string  `json:"siteId"`
			Address     string  `json:"address"`
			Lat         float64 `json:"lat"`
			Lng         float64 `json:"lng"`
			WindowStart string  `json:"windowStart"`
			WindowEnd   string  `json:"windowEnd"`
			GeofenceID  string  `json:"geofenceId"`
		} `json:"stops"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := dispatch.CreateJobInput{
		Reference:            body.Reference,
		CustomerName:         body.CustomerName,
		Priority:             body.Priority,
		Notes:                body.Notes,
		VehicleID:            body.VehicleID,
		DriverID:             body.DriverID,
		AssetID:              body.AssetID,
		BranchID:             body.BranchID,
		RequiredPayloadKg:    body.RequiredPayloadKg,
		RequiredLicenseClass: body.RequiredLicenseClass,
		QuotedRevenue:        body.QuotedRevenue,
		ScheduledStart:       parseOptTime(body.ScheduledStart),
		ScheduledEnd:         parseOptTime(body.ScheduledEnd),
		CreatedBy:            p.UserID,
	}
	for _, st := range body.Stops {
		in.Stops = append(in.Stops, dispatch.StopInput{
			Kind: st.Kind, SiteID: st.SiteID, Address: st.Address, Lat: st.Lat, Lng: st.Lng,
			WindowStart: parseOptTime(st.WindowStart), WindowEnd: parseOptTime(st.WindowEnd),
			GeofenceID: st.GeofenceID,
		})
	}
	j, err := h.deps.Dispatch.CreateJob(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.create", j.ID)
	httpx.WriteJSON(w, http.StatusCreated, j)
}

func (h *Handler) updateJob(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Reference      *string  `json:"reference"`
		CustomerName   *string  `json:"customerName"`
		Priority       *string  `json:"priority"`
		Notes          *string  `json:"notes"`
		AssetID        *string  `json:"assetId"`
		QuotedRevenue  *float64 `json:"quotedRevenue"`
		ScheduledStart *string  `json:"scheduledStart"`
		ScheduledEnd   *string  `json:"scheduledEnd"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := dispatch.UpdateJobInput{
		Reference: body.Reference, CustomerName: body.CustomerName,
		Priority: body.Priority, Notes: body.Notes, AssetID: body.AssetID,
		QuotedRevenue: body.QuotedRevenue,
	}
	if body.ScheduledStart != nil {
		in.ScheduledStart = parseOptTime(*body.ScheduledStart)
	}
	if body.ScheduledEnd != nil {
		in.ScheduledEnd = parseOptTime(*body.ScheduledEnd)
	}
	j, err := h.deps.Dispatch.UpdateJob(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.update", j.ID)
	httpx.WriteJSON(w, http.StatusOK, j)
}

func (h *Handler) assignJob(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	var body struct {
		VehicleID string `json:"vehicleId"`
		DriverID  string `json:"driverId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	j, blockers, err := h.deps.Dispatch.AssignJob(r.Context(), tid, r.PathValue("id"), body.VehicleID, body.DriverID, p.UserID)
	if err != nil {
		if ae, ok := err.(*apperr.Error); ok && ae.Code == apperr.CodeConflict {
			httpx.WriteJSON(w, http.StatusConflict, map[string]any{
				"code": ae.Code, "message": ae.Message, "blockers": blockers,
			})
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.assign", j.ID)
	h.invalidateJobRouteCache(tid, j.ID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"job": j, "blockers": blockers})
}

func (h *Handler) setJobStatus(w http.ResponseWriter, r *http.Request) {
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
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.claimHTTPIdempotency(w, r, "http:job-status") {
		return
	}
	j, err := h.deps.Dispatch.SetJobStatus(r.Context(), tid, r.PathValue("id"), body.Status, body.Reason, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "job.status", j.ID)
	httpx.WriteJSON(w, http.StatusOK, j)
}

func (h *Handler) jobTimeline(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Dispatch.Timeline(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) addJobStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Kind        string  `json:"kind"`
		SiteID      string  `json:"siteId"`
		Address     string  `json:"address"`
		Lat         float64 `json:"lat"`
		Lng         float64 `json:"lng"`
		WindowStart string  `json:"windowStart"`
		WindowEnd   string  `json:"windowEnd"`
		GeofenceID  string  `json:"geofenceId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	st, err := h.deps.Dispatch.AddStop(r.Context(), tid, r.PathValue("id"), dispatch.StopInput{
		Kind: body.Kind, SiteID: body.SiteID, Address: body.Address, Lat: body.Lat, Lng: body.Lng,
		WindowStart: parseOptTime(body.WindowStart), WindowEnd: parseOptTime(body.WindowEnd),
		GeofenceID: body.GeofenceID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.invalidateJobRouteCache(tid, r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusCreated, st)
}

func (h *Handler) updateJobStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Kind        string  `json:"kind"`
		SiteID      string  `json:"siteId"`
		Address     string  `json:"address"`
		Lat         float64 `json:"lat"`
		Lng         float64 `json:"lng"`
		WindowStart string  `json:"windowStart"`
		WindowEnd   string  `json:"windowEnd"`
		GeofenceID  string  `json:"geofenceId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	st, err := h.deps.Dispatch.UpdateStop(r.Context(), tid, r.PathValue("id"), r.PathValue("stopId"), dispatch.StopInput{
		Kind: body.Kind, SiteID: body.SiteID, Address: body.Address, Lat: body.Lat, Lng: body.Lng,
		WindowStart: parseOptTime(body.WindowStart), WindowEnd: parseOptTime(body.WindowEnd),
		GeofenceID: body.GeofenceID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.invalidateJobRouteCache(tid, r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) deleteJobStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.deps.Dispatch.DeleteStop(r.Context(), tid, r.PathValue("id"), r.PathValue("stopId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.invalidateJobRouteCache(tid, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) reorderJobStops(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		StopIDs []string `json:"stopIds"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.deps.Dispatch.ReorderStops(r.Context(), tid, r.PathValue("id"), body.StopIDs); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.invalidateJobRouteCache(tid, r.PathValue("id"))
	j, err := h.deps.Dispatch.GetJob(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, j)
}

func (h *Handler) arriveJobStop(w http.ResponseWriter, r *http.Request) {
	h.stopAction(w, r, "arrive")
}
func (h *Handler) completeJobStop(w http.ResponseWriter, r *http.Request) {
	h.stopAction(w, r, "complete")
}
func (h *Handler) skipJobStop(w http.ResponseWriter, r *http.Request) {
	h.stopAction(w, r, "skip")
}

func (h *Handler) stopAction(w http.ResponseWriter, r *http.Request, action string) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	jobID := r.PathValue("id")
	stopID := r.PathValue("stopId")
	j0, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j0); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var st dispatch.Stop
	switch action {
	case "arrive":
		st, err = h.deps.Dispatch.ArriveStop(r.Context(), tid, jobID, stopID, p.UserID)
	case "complete":
		st, err = h.deps.Dispatch.CompleteStop(r.Context(), tid, jobID, stopID, p.UserID)
	case "skip":
		st, err = h.deps.Dispatch.SkipStop(r.Context(), tid, jobID, stopID, p.UserID)
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.invalidateJobRouteCache(tid, jobID)
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) submitPOD(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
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
	p, _ := auth.FromContext(r.Context())
	jobID := r.PathValue("id")
	stopID := r.PathValue("stopId")
	j0, err := h.deps.Dispatch.GetJob(r.Context(), tid, jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.assertJobAccess(r, j0); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.claimHTTPIdempotency(w, r, "http:pod") {
		return
	}

	maxBytes := h.deps.MaxImageBytes
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	_ = r.ParseMultipartForm(maxBytes * 2)

	signedBy := r.FormValue("signedBy")
	notes := r.FormValue("notes")
	lat, _ := strconv.ParseFloat(r.FormValue("lat"), 64)
	lng, _ := strconv.ParseFloat(r.FormValue("lng"), 64)

	pod := dispatch.POD{
		JobID: jobID, StopID: stopID, SignedBy: signedBy, Notes: notes,
		Lat: lat, Lng: lng, CapturedBy: p.UserID,
	}

	if f, hdr, err := r.FormFile("photo"); err == nil {
		defer f.Close()
		key := storage.ObjectKey(tid, "pod", stopID, "photo", hdr.Filename)
		ct := hdr.Header.Get("Content-Type")
		if err := h.deps.Storage.Put(r.Context(), key, f, hdr.Size, ct); err != nil {
			httpx.WriteError(w, err)
			return
		}
		pod.PhotoKey = key
	}
	if f, hdr, err := r.FormFile("signature"); err == nil {
		defer f.Close()
		key := storage.ObjectKey(tid, "pod", stopID, "signature", hdr.Filename)
		ct := hdr.Header.Get("Content-Type")
		if err := h.deps.Storage.Put(r.Context(), key, f, hdr.Size, ct); err != nil {
			httpx.WriteError(w, err)
			return
		}
		pod.SignatureKey = key
	}

	out, err := h.deps.Dispatch.SubmitPOD(r.Context(), tid, pod)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Completing POD for delivery also completes the stop.
	_, _ = h.deps.Dispatch.CompleteStop(r.Context(), tid, jobID, stopID, p.UserID)
	h.recordAudit(r, tid, "pod.submit", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) getPODFile(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) || h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pod, err := h.deps.Dispatch.GetPOD(r.Context(), tid, r.PathValue("podId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	kind := r.PathValue("kind")
	key := pod.PhotoKey
	if kind == "signature" {
		key = pod.SignatureKey
	}
	if key == "" {
		httpx.WriteError(w, apperr.NotFound("file"))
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
	}
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) listExceptions(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	day := time.Now().UTC()
	if d := r.URL.Query().Get("date"); d != "" {
		if t, err := time.Parse("2006-01-02", d); err == nil {
			day = t
		}
	}
	items, err := h.deps.Dispatch.ListExceptions(r.Context(), tid, day)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listDVIRTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Dispatch.ListDVIRTemplates(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) submitDVIR(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body dispatch.DVIRSubmission
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.DriverID == "" {
		body.DriverID = h.actorDriverID(r)
	}
	if !h.claimHTTPIdempotency(w, r, "http:dvir") {
		return
	}
	out, err := h.deps.Dispatch.SubmitDVIR(r.Context(), tid, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "dvir.submit", out.ID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) listVehicleDVIR(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Dispatch.ListDVIRForVehicle(r.Context(), tid, r.PathValue("id"), 20)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) scheduleVehicleService(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	vehicleID := r.PathValue("id")
	v, err := h.deps.Vehicles.Get(r.Context(), tid, vehicleID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Type               string  `json:"type"`
		Priority           string  `json:"priority"`
		Due                string  `json:"dueAt"`
		Assignee           string  `json:"assignee"`
		OdometerDue        float64 `json:"odometerDue"`
		MeterIntervalKm    float64 `json:"meterIntervalKm"`
		EngineHoursDue     float64 `json:"engineHoursDue"`
		MeterIntervalHours float64 `json:"meterIntervalHours"`
		BlocksDispatch     bool    `json:"blocksDispatch"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.Type == "" {
		body.Type = "Scheduled service"
	}
	if body.Priority == "" {
		body.Priority = "Medium"
	}
	wo, err := h.deps.Catalog.CreateWorkOrder(r.Context(), tid, catalog.WorkOrder{
		Vehicle:            v.Plate,
		Type:               body.Type,
		Priority:           body.Priority,
		Due:                body.Due,
		Assignee:           body.Assignee,
		Status:             "scheduled",
		OdometerDue:        body.OdometerDue,
		MeterIntervalKm:    body.MeterIntervalKm,
		EngineHoursDue:     body.EngineHoursDue,
		MeterIntervalHours: body.MeterIntervalHours,
		BlocksDispatch:     body.BlocksDispatch,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "vehicle.schedule_service", vehicleID)
	httpx.WriteJSON(w, http.StatusCreated, wo)
}

func (h *Handler) createFuelLog(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	var body struct {
		VehicleID string  `json:"vehicleId"`
		JobID     string  `json:"jobId"`
		Liters    float64 `json:"liters"`
		CostMAD   float64 `json:"costMad"`
		Odometer  float64 `json:"odometer"`
		Notes     string  `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.Dispatch.CreateFuelLog(r.Context(), tid, dispatch.FuelLog{
		VehicleID: body.VehicleID, JobID: body.JobID, Liters: body.Liters,
		CostMAD: body.CostMAD, Odometer: body.Odometer, Notes: body.Notes, LoggedBy: p.UserID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) listFuelLogs(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Dispatch.ListFuelLogs(r.Context(), tid, r.URL.Query().Get("vehicleId"), 50)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getFuelLogReceipt(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) || h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	log, err := h.deps.Dispatch.GetFuelLog(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if log.ReceiptKey == "" {
		httpx.WriteError(w, apperr.NotFound("receipt"))
		return
	}
	obj, err := h.deps.Storage.Get(r.Context(), log.ReceiptKey)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer obj.Body.Close()
	if obj.ContentType != "" {
		w.Header().Set("Content-Type", obj.ContentType)
	}
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) hitchVehicle(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		AssetID string `json:"assetId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.deps.Dispatch.HitchAsset(r.Context(), tid, r.PathValue("id"), body.AssetID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) unhitchVehicle(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.deps.Dispatch.UnhitchAsset(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) createDriverShift(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		DriverID string `json:"driverId"`
		StartAt  string `json:"startAt"`
		EndAt    string `json:"endAt"`
		Status   string `json:"status"`
		Notes    string `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	start := parseOptTime(body.StartAt)
	end := parseOptTime(body.EndAt)
	if start == nil || end == nil {
		httpx.WriteError(w, apperr.Validation("startAt and endAt required"))
		return
	}
	out, err := h.deps.Dispatch.CreateShift(r.Context(), tid, dispatch.DriverShift{
		DriverID: body.DriverID, StartAt: *start, EndAt: *end, Status: body.Status, Notes: body.Notes,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) listDriverShifts(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Dispatch.ListShifts(r.Context(), tid, r.URL.Query().Get("driverId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) canAssignPreview(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	vehicleID := r.URL.Query().Get("vehicleId")
	driverID := r.URL.Query().Get("driverId")
	jobID := strings.TrimSpace(r.URL.Query().Get("jobId"))
	blockers, err := h.deps.Dispatch.CanAssign(r.Context(), tid, vehicleID, driverID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	blocked := false
	for _, b := range blockers {
		if b.Severity == "block" {
			blocked = true
			break
		}
	}
	out := map[string]any{"ok": !blocked, "blockers": blockers}
	if jobID != "" {
		if eta := h.roadEtaSecForAssign(r, tid, vehicleID, jobID); eta >= 0 {
			out["roadEtaSec"] = eta
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getDispatchSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := h.deps.Dispatch.GetSettings(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchDispatchSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireDispatch(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := dispatch.PatchSettingsInput{}
	if v, ok := raw["detourAlertEnabled"].(bool); ok {
		in.DetourAlertEnabled = &v
	}
	if v, ok := raw["detourCorridorRadiusM"].(float64); ok {
		n := int(v)
		in.DetourCorridorRadiusM = &n
	}
	if v, ok := raw["detourMinMinutes"].(float64); ok {
		n := int(v)
		in.DetourMinMinutes = &n
	}
	if v, ok := raw["routeCostPerKm"].(float64); ok {
		in.RouteCostPerKm = &v
	}
	item, err := h.deps.Dispatch.PatchSettings(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "dispatch.settings.patch", tid)
	httpx.WriteJSON(w, http.StatusOK, item)
}
