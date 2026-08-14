package v1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireSchool(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementSchoolTransport)
}

func (h *Handler) schoolSvc(w http.ResponseWriter) school.Service {
	if h.deps.School == nil {
		httpx.WriteError(w, apperr.Unavailable("school unavailable"))
		return nil
	}
	return h.deps.School
}

func (h *Handler) listSchoolStudents(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	f := school.StudentListFilter{
		Q:      strings.TrimSpace(r.URL.Query().Get("q")),
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
	}
	items, err := svc.ListStudents(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSchoolStudent(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.CreateStudentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateStudent(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.student.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getSchoolStudent(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetStudent(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolStudent(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := school.PatchStudentInput{}
	if v, ok := raw["firstName"].(string); ok {
		in.FirstName = &v
	}
	if v, ok := raw["lastName"].(string); ok {
		in.LastName = &v
	}
	if v, ok := raw["externalRef"].(string); ok {
		in.ExternalRef = &v
	}
	if v, ok := raw["grade"].(string); ok {
		in.Grade = &v
	}
	if v, ok := raw["className"].(string); ok {
		in.ClassName = &v
	}
	if v, ok := raw["status"].(string); ok {
		in.Status = &v
	}
	if v, ok := raw["medicalNotes"].(string); ok {
		in.MedicalNotes = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	item, err := svc.PatchStudent(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.student.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listSchoolGuardians(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListGuardians(r.Context(), tid, school.GuardianListFilter{Q: strings.TrimSpace(r.URL.Query().Get("q"))})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSchoolGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.CreateGuardianInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateGuardian(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.guardian.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getSchoolGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetGuardian(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := school.PatchGuardianInput{}
	if v, ok := raw["name"].(string); ok {
		in.Name = &v
	}
	if v, ok := raw["email"].(string); ok {
		in.Email = &v
	}
	if v, ok := raw["phone"].(string); ok {
		in.Phone = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	if v, ok := raw["notifyEmail"].(bool); ok {
		in.NotifyEmail = &v
	}
	if v, ok := raw["notifySms"].(bool); ok {
		in.NotifySMS = &v
	}
	if v, ok := raw["notifyPush"].(bool); ok {
		in.NotifyPush = &v
	}
	item, err := svc.PatchGuardian(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.guardian.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) linkSchoolGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.LinkGuardianInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.LinkGuardian(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.guardian.link", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) unlinkSchoolGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	if err := svc.UnlinkGuardian(r.Context(), tid, r.PathValue("id"), r.PathValue("guardianId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.guardian.unlink", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listSchoolStudentGuardians(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListStudentGuardians(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listSchoolRoutes(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	f := school.RouteListFilter{}
	if v := strings.TrimSpace(r.URL.Query().Get("active")); v != "" {
		b := v == "true" || v == "1"
		f.Active = &b
	}
	items, err := svc.ListRoutes(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSchoolRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.CreateRouteInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateRoute(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.route.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getSchoolRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetRoute(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolRoute(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := school.PatchRouteInput{}
	if v, ok := raw["name"].(string); ok {
		in.Name = &v
	}
	if v, ok := raw["code"].(string); ok {
		in.Code = &v
	}
	if v, ok := raw["direction"].(string); ok {
		in.Direction = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	if v, ok := raw["active"].(bool); ok {
		in.Active = &v
	}
	item, err := svc.PatchRoute(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.route.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listSchoolRouteStops(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListStops(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSchoolRouteStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.CreateStopInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateStop(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.stop.create", item.ID)
	h.invalidateSchoolRouteCache(tid, r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) reorderSchoolRouteStops(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.ReorderStopsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := svc.ReorderStops(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.stops.reorder", r.PathValue("id"))
	h.invalidateSchoolRouteCache(tid, r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getSchoolStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetStop(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := school.PatchStopInput{}
	if v, ok := raw["name"].(string); ok {
		in.Name = &v
	}
	if v, ok := raw["siteId"].(string); ok {
		in.SiteID = &v
	}
	if v, ok := raw["windowStart"].(string); ok {
		in.WindowStart = &v
	}
	if v, ok := raw["windowEnd"].(string); ok {
		in.WindowEnd = &v
	}
	if v, ok := raw["geofenceId"].(string); ok {
		in.GeofenceID = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	if v, ok := raw["lat"].(float64); ok {
		in.Lat = &v
	}
	if v, ok := raw["lng"].(float64); ok {
		in.Lng = &v
	}
	if v, ok := raw["radiusM"].(float64); ok {
		n := int(v)
		in.RadiusM = &n
	}
	if v, ok := raw["seq"].(float64); ok {
		n := int(v)
		in.Seq = &n
	}
	item, err := svc.PatchStop(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.stop.patch", item.ID)
	h.invalidateSchoolRouteCache(tid, item.RouteID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteSchoolStop(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	existing, _ := svc.GetStop(r.Context(), tid, id)
	if err := svc.DeleteStop(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if existing.RouteID != "" {
		h.invalidateSchoolRouteCache(tid, existing.RouteID)
	}
	h.recordAudit(r, tid, "school.stop.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setSchoolStopPassengers(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.SetPassengersInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ids, err := svc.SetStopPassengers(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.stop.passengers", r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"studentIds": ids})
}

func (h *Handler) listSchoolStopPassengers(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	ids, err := svc.ListStopPassengers(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"studentIds": ids})
}

func (h *Handler) listSchoolAssignments(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	f := school.AssignmentListFilter{
		Status:    strings.TrimSpace(r.URL.Query().Get("status")),
		RouteID:   strings.TrimSpace(r.URL.Query().Get("routeId")),
		VehicleID: strings.TrimSpace(r.URL.Query().Get("vehicleId")),
		DriverID:  strings.TrimSpace(r.URL.Query().Get("driverId")),
	}
	items, err := svc.ListAssignments(r.Context(), tid, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSchoolAssignment(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var in school.CreateAssignmentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateAssignment(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.assignment.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getSchoolAssignment(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetAssignment(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolAssignment(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := school.PatchAssignmentInput{}
	if v, ok := raw["routeId"].(string); ok {
		in.RouteID = &v
	}
	if v, ok := raw["vehicleId"].(string); ok {
		in.VehicleID = &v
	}
	if v, ok := raw["driverId"].(string); ok {
		in.DriverID = &v
	}
	if v, ok := raw["status"].(string); ok {
		in.Status = &v
	}
	if v, ok := raw["notes"].(string); ok {
		in.Notes = &v
	}
	if _, ok := raw["effectiveFrom"]; ok {
		if raw["effectiveFrom"] == nil {
			in.ClearFrom = true
		} else if s, ok := raw["effectiveFrom"].(string); ok && strings.TrimSpace(s) != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				in.EffectiveFrom = &t
			} else if t, err := time.Parse("2006-01-02", s); err == nil {
				in.EffectiveFrom = &t
			}
		}
	}
	if _, ok := raw["effectiveTo"]; ok {
		if raw["effectiveTo"] == nil {
			in.ClearTo = true
		} else if s, ok := raw["effectiveTo"].(string); ok && strings.TrimSpace(s) != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				in.EffectiveTo = &t
			} else if t, err := time.Parse("2006-01-02", s); err == nil {
				in.EffectiveTo = &t
			}
		}
	}
	item, err := svc.PatchAssignment(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.assignment.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) getSchoolSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetSettings(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := school.PatchSettingsInput{}
	if v, ok := raw["positionSource"].(string); ok {
		in.PositionSource = &v
	}
	if v, ok := raw["precisionM"].(float64); ok {
		n := int(v)
		in.PrecisionM = &n
	}
	if v, ok := raw["shareMedicalWithDriver"].(bool); ok {
		in.ShareMedicalWithDriver = &v
	}
	if v, ok := raw["autoBoard"].(bool); ok {
		in.AutoBoard = &v
	}
	if v, ok := raw["corridorRadiusM"].(float64); ok {
		n := int(v)
		in.CorridorRadiusM = &n
	}
	if v, ok := raw["arrivalImminentM"].(float64); ok {
		n := int(v)
		in.ArrivalImminentM = &n
	}
	if v, ok := raw["notifyParentOnDeviation"].(bool); ok {
		in.NotifyParentOnDeviation = &v
	}
	item, err := svc.PatchSettings(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.settings.patch", tid)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listSchoolSafety(w http.ResponseWriter, r *http.Request) {
	if !h.requireSchool(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.schoolSvc(w)
	if svc == nil {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := 50
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			limit = n
		}
	}
	items, err := svc.ListSafetyAlerts(r.Context(), tid, status, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []school.SafetyAlert{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
