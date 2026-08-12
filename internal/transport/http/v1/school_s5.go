package v1

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/school"
)

func (h *Handler) listSchoolCalendarExceptions(w http.ResponseWriter, r *http.Request) {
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
	items, err := svc.ListCalendarExceptions(r.Context(), tid, school.CalendarExceptionListFilter{
		From:    strings.TrimSpace(r.URL.Query().Get("from")),
		To:      strings.TrimSpace(r.URL.Query().Get("to")),
		RouteID: strings.TrimSpace(r.URL.Query().Get("routeId")),
		Kind:    strings.TrimSpace(r.URL.Query().Get("kind")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createSchoolCalendarException(w http.ResponseWriter, r *http.Request) {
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
	var in school.CreateCalendarExceptionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateCalendarException(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.calendar.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getSchoolCalendarException(w http.ResponseWriter, r *http.Request) {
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
	item, err := svc.GetCalendarException(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchSchoolCalendarException(w http.ResponseWriter, r *http.Request) {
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
	var in school.PatchCalendarExceptionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchCalendarException(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.calendar.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteSchoolCalendarException(w http.ResponseWriter, r *http.Request) {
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
	if err := svc.DeleteCalendarException(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "school.calendar.delete", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listSchoolAttendanceReport(w http.ResponseWriter, r *http.Request) {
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
	items, err := svc.ListAttendanceReport(r.Context(), tid, school.AttendanceReportFilter{
		From:      strings.TrimSpace(r.URL.Query().Get("from")),
		To:        strings.TrimSpace(r.URL.Query().Get("to")),
		RouteID:   strings.TrimSpace(r.URL.Query().Get("routeId")),
		StudentID: strings.TrimSpace(r.URL.Query().Get("studentId")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if wantsCSV(r) {
		writeSchoolAttendanceCSV(w, items)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listSchoolOnTimeReport(w http.ResponseWriter, r *http.Request) {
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
	items, err := svc.ListOnTimeReport(r.Context(), tid, school.OnTimeReportFilter{
		From:    strings.TrimSpace(r.URL.Query().Get("from")),
		To:      strings.TrimSpace(r.URL.Query().Get("to")),
		RouteID: strings.TrimSpace(r.URL.Query().Get("routeId")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if wantsCSV(r) {
		writeSchoolOnTimeCSV(w, items)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func writeSchoolAttendanceCSV(w http.ResponseWriter, items []school.AttendanceReportRow) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="school-attendance.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"studentId", "studentName", "grade", "className", "runDays",
		"boardedCount", "alightedCount", "absentCount", "noShowCount",
	})
	for _, row := range items {
		_ = cw.Write([]string{
			row.StudentID, row.StudentName, row.Grade, row.ClassName,
			strconv.Itoa(row.RunDays),
			strconv.Itoa(row.BoardedCount), strconv.Itoa(row.AlightedCount),
			strconv.Itoa(row.AbsentCount), strconv.Itoa(row.NoShowCount),
		})
	}
	cw.Flush()
}

func writeSchoolOnTimeCSV(w http.ResponseWriter, items []school.OnTimeReportRow) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="school-on-time.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"date", "runId", "routeId", "routeName", "stopId", "stopName",
		"windowStart", "windowEnd", "arrivedAt", "delayMinutes", "onTime", "status",
	})
	for _, row := range items {
		delay := ""
		if row.DelayMinutes != nil {
			delay = strconv.Itoa(*row.DelayMinutes)
		}
		onTime := ""
		if row.OnTime != nil {
			onTime = strconv.FormatBool(*row.OnTime)
		}
		_ = cw.Write([]string{
			row.Date, row.RunID, row.RouteID, row.RouteName, row.StopID, row.StopName,
			row.WindowStart, row.WindowEnd, formatOptTime(row.ArrivedAt), delay, onTime, row.Status,
		})
	}
	cw.Flush()
}
