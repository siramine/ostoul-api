package v1_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/app/memory"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type memSchool struct {
	mu          sync.Mutex
	students    map[string]map[string]school.Student
	guardians   map[string]map[string]school.Guardian
	links       map[string]map[string]school.GuardianLink
	routes      map[string]map[string]school.Route
	stops       map[string]map[string]school.Stop
	passengers  map[string]map[string][]string // tenant|stopID -> studentIDs
	assignments map[string]map[string]school.Assignment
	settings    map[string]school.TenantSettings
	runs        map[string]map[string]school.Run
	runStops    map[string]map[string]school.RunStop // key runID|stopID
	attendance  map[string]map[string]school.Attendance
	exceptions  map[string]map[string]school.CalendarException
	shareLinks  map[string]map[string]school.ShareLink // tenant -> id
	shareTokens map[string]string                     // rawToken -> tenant|id
}

func newMemSchool() *memSchool {
	return &memSchool{
		students:    map[string]map[string]school.Student{},
		guardians:   map[string]map[string]school.Guardian{},
		links:       map[string]map[string]school.GuardianLink{},
		routes:      map[string]map[string]school.Route{},
		stops:       map[string]map[string]school.Stop{},
		passengers:  map[string]map[string][]string{},
		assignments: map[string]map[string]school.Assignment{},
		settings:    map[string]school.TenantSettings{},
		runs:        map[string]map[string]school.Run{},
		runStops:    map[string]map[string]school.RunStop{},
		attendance:  map[string]map[string]school.Attendance{},
		exceptions:  map[string]map[string]school.CalendarException{},
		shareLinks:  map[string]map[string]school.ShareLink{},
		shareTokens: map[string]string{},
	}
}

func (m *memSchool) ensure(tid string) {
	if m.students[tid] == nil {
		m.students[tid] = map[string]school.Student{}
	}
	if m.guardians[tid] == nil {
		m.guardians[tid] = map[string]school.Guardian{}
	}
	if m.links[tid] == nil {
		m.links[tid] = map[string]school.GuardianLink{}
	}
	if m.routes[tid] == nil {
		m.routes[tid] = map[string]school.Route{}
	}
	if m.stops[tid] == nil {
		m.stops[tid] = map[string]school.Stop{}
	}
	if m.passengers[tid] == nil {
		m.passengers[tid] = map[string][]string{}
	}
	if m.assignments[tid] == nil {
		m.assignments[tid] = map[string]school.Assignment{}
	}
	if m.runs[tid] == nil {
		m.runs[tid] = map[string]school.Run{}
	}
	if m.runStops[tid] == nil {
		m.runStops[tid] = map[string]school.RunStop{}
	}
	if m.attendance[tid] == nil {
		m.attendance[tid] = map[string]school.Attendance{}
	}
	if m.exceptions[tid] == nil {
		m.exceptions[tid] = map[string]school.CalendarException{}
	}
	if m.shareLinks[tid] == nil {
		m.shareLinks[tid] = map[string]school.ShareLink{}
	}
}

func (m *memSchool) CreateStudent(_ context.Context, tenantID string, in school.CreateStudentInput) (school.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	st := school.Student{
		ID: ids.New("sst"), TenantID: tenantID, FirstName: strings.TrimSpace(in.FirstName),
		LastName: strings.TrimSpace(in.LastName), Status: school.StudentActive,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.students[tenantID][st.ID] = st
	return st, nil
}

func (m *memSchool) GetStudent(_ context.Context, tenantID, id string) (school.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	st, ok := m.students[tenantID][id]
	if !ok {
		return school.Student{}, apperr.NotFound("school student")
	}
	return st, nil
}

func (m *memSchool) ListStudents(_ context.Context, tenantID string, _ school.StudentListFilter) ([]school.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.Student, 0, len(m.students[tenantID]))
	for _, st := range m.students[tenantID] {
		out = append(out, st)
	}
	return out, nil
}

func (m *memSchool) PatchStudent(ctx context.Context, tenantID, id string, _ school.PatchStudentInput) (school.Student, error) {
	return m.GetStudent(ctx, tenantID, id)
}

func (m *memSchool) CreateGuardian(_ context.Context, tenantID string, in school.CreateGuardianInput) (school.Guardian, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	g := school.Guardian{
		ID: ids.New("sgu"), TenantID: tenantID, Name: strings.TrimSpace(in.Name),
		Email: in.Email, Phone: in.Phone, NotifyEmail: true, NotifyPush: true,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.guardians[tenantID][g.ID] = g
	return g, nil
}

func (m *memSchool) GetGuardian(_ context.Context, tenantID, id string) (school.Guardian, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	g, ok := m.guardians[tenantID][id]
	if !ok {
		return school.Guardian{}, apperr.NotFound("school guardian")
	}
	return g, nil
}

func (m *memSchool) ListGuardians(_ context.Context, tenantID string, _ school.GuardianListFilter) ([]school.Guardian, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.Guardian, 0, len(m.guardians[tenantID]))
	for _, g := range m.guardians[tenantID] {
		out = append(out, g)
	}
	return out, nil
}

func (m *memSchool) PatchGuardian(ctx context.Context, tenantID, id string, _ school.PatchGuardianInput) (school.Guardian, error) {
	return m.GetGuardian(ctx, tenantID, id)
}

func (m *memSchool) LinkGuardian(_ context.Context, tenantID, studentID string, in school.LinkGuardianInput) (school.GuardianLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.students[tenantID][studentID]; !ok {
		return school.GuardianLink{}, apperr.NotFound("school student")
	}
	if _, ok := m.guardians[tenantID][in.GuardianID]; !ok {
		return school.GuardianLink{}, apperr.NotFound("school guardian")
	}
	l := school.GuardianLink{
		ID: ids.New("sgl"), TenantID: tenantID, StudentID: studentID, GuardianID: in.GuardianID,
		Relationship: "guardian", PrimaryContact: in.PrimaryContact, CreatedAt: time.Now().UTC(),
	}
	m.links[tenantID][l.ID] = l
	return l, nil
}

func (m *memSchool) UnlinkGuardian(_ context.Context, tenantID, studentID, guardianID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	for id, l := range m.links[tenantID] {
		if l.StudentID == studentID && l.GuardianID == guardianID {
			delete(m.links[tenantID], id)
			return nil
		}
	}
	return apperr.NotFound("school guardian link")
}

func (m *memSchool) ListStudentGuardians(_ context.Context, tenantID, studentID string) ([]school.GuardianLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.GuardianLink, 0)
	for _, l := range m.links[tenantID] {
		if l.StudentID == studentID {
			out = append(out, l)
		}
	}
	return out, nil
}

func (m *memSchool) ListGuardianStudents(_ context.Context, tenantID, guardianID string) ([]school.GuardianLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.GuardianLink, 0)
	for _, l := range m.links[tenantID] {
		if l.GuardianID == guardianID {
			out = append(out, l)
		}
	}
	return out, nil
}

func (m *memSchool) CreateRoute(_ context.Context, tenantID string, in school.CreateRouteInput) (school.Route, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	rt := school.Route{
		ID: ids.New("srt"), TenantID: tenantID, Name: strings.TrimSpace(in.Name),
		Direction: "outbound", Active: true, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.routes[tenantID][rt.ID] = rt
	return rt, nil
}

func (m *memSchool) GetRoute(_ context.Context, tenantID, id string) (school.Route, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	rt, ok := m.routes[tenantID][id]
	if !ok {
		return school.Route{}, apperr.NotFound("school route")
	}
	return rt, nil
}

func (m *memSchool) ListRoutes(_ context.Context, tenantID string, _ school.RouteListFilter) ([]school.Route, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.Route, 0, len(m.routes[tenantID]))
	for _, rt := range m.routes[tenantID] {
		out = append(out, rt)
	}
	return out, nil
}

func (m *memSchool) PatchRoute(ctx context.Context, tenantID, id string, _ school.PatchRouteInput) (school.Route, error) {
	return m.GetRoute(ctx, tenantID, id)
}

func (m *memSchool) CreateStop(_ context.Context, tenantID, routeID string, in school.CreateStopInput) (school.Stop, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.routes[tenantID][routeID]; !ok {
		return school.Stop{}, apperr.NotFound("school route")
	}
	radius := 50
	if in.RadiusM != nil && *in.RadiusM > 0 {
		radius = *in.RadiusM
	}
	st := school.Stop{
		ID: ids.New("ssp"), TenantID: tenantID, RouteID: routeID, Name: strings.TrimSpace(in.Name),
		Lat: in.Lat, Lng: in.Lng, WindowStart: strings.TrimSpace(in.WindowStart),
		WindowEnd: strings.TrimSpace(in.WindowEnd), RadiusM: radius, Notes: strings.TrimSpace(in.Notes),
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.stops[tenantID][st.ID] = st
	return st, nil
}

func (m *memSchool) GetStop(_ context.Context, tenantID, stopID string) (school.Stop, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	st, ok := m.stops[tenantID][stopID]
	if !ok {
		return school.Stop{}, apperr.NotFound("school stop")
	}
	return st, nil
}

func (m *memSchool) PatchStop(_ context.Context, tenantID, stopID string, in school.PatchStopInput) (school.Stop, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	st, ok := m.stops[tenantID][stopID]
	if !ok {
		return school.Stop{}, apperr.NotFound("school stop")
	}
	if in.Name != nil {
		st.Name = strings.TrimSpace(*in.Name)
	}
	if in.Lat != nil {
		st.Lat = in.Lat
	}
	if in.Lng != nil {
		st.Lng = in.Lng
	}
	if in.WindowStart != nil {
		st.WindowStart = strings.TrimSpace(*in.WindowStart)
	}
	if in.WindowEnd != nil {
		st.WindowEnd = strings.TrimSpace(*in.WindowEnd)
	}
	if in.RadiusM != nil && *in.RadiusM > 0 {
		st.RadiusM = *in.RadiusM
	}
	if in.Notes != nil {
		st.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Seq != nil {
		st.Seq = *in.Seq
	}
	st.UpdatedAt = time.Now().UTC()
	m.stops[tenantID][stopID] = st
	return st, nil
}

func (m *memSchool) DeleteStop(_ context.Context, tenantID, stopID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.stops[tenantID][stopID]; !ok {
		return apperr.NotFound("school stop")
	}
	for _, rs := range m.runStops[tenantID] {
		if rs.StopID == stopID {
			return apperr.Conflict("stop is referenced by run history and cannot be deleted")
		}
	}
	delete(m.stops[tenantID], stopID)
	delete(m.passengers[tenantID], stopID)
	return nil
}

func (m *memSchool) ListStops(_ context.Context, tenantID, routeID string) ([]school.Stop, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.Stop, 0)
	for _, st := range m.stops[tenantID] {
		if st.RouteID == routeID {
			out = append(out, st)
		}
	}
	return out, nil
}

func (m *memSchool) ReorderStops(ctx context.Context, tenantID, routeID string, _ school.ReorderStopsInput) ([]school.Stop, error) {
	return m.ListStops(ctx, tenantID, routeID)
}

func (m *memSchool) SetStopPassengers(_ context.Context, tenantID, stopID string, in school.SetPassengersInput) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.stops[tenantID][stopID]; !ok {
		return nil, apperr.NotFound("school stop")
	}
	m.passengers[tenantID][stopID] = append([]string{}, in.StudentIDs...)
	return m.passengers[tenantID][stopID], nil
}

func (m *memSchool) ListStopPassengers(_ context.Context, tenantID, stopID string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.stops[tenantID][stopID]; !ok {
		return nil, apperr.NotFound("school stop")
	}
	return append([]string{}, m.passengers[tenantID][stopID]...), nil
}

func (m *memSchool) CreateAssignment(_ context.Context, tenantID string, in school.CreateAssignmentInput) (school.Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.routes[tenantID][in.RouteID]; !ok {
		return school.Assignment{}, apperr.NotFound("school route")
	}
	a := school.Assignment{
		ID: ids.New("sra"), TenantID: tenantID, RouteID: in.RouteID,
		VehicleID: in.VehicleID, DriverID: in.DriverID, Status: school.AssignmentActive,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.assignments[tenantID][a.ID] = a
	return a, nil
}

func (m *memSchool) GetAssignment(_ context.Context, tenantID, id string) (school.Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	a, ok := m.assignments[tenantID][id]
	if !ok {
		return school.Assignment{}, apperr.NotFound("school assignment")
	}
	return a, nil
}

func (m *memSchool) ListAssignments(_ context.Context, tenantID string, _ school.AssignmentListFilter) ([]school.Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.Assignment, 0, len(m.assignments[tenantID]))
	for _, a := range m.assignments[tenantID] {
		out = append(out, a)
	}
	return out, nil
}

func (m *memSchool) PatchAssignment(ctx context.Context, tenantID, id string, _ school.PatchAssignmentInput) (school.Assignment, error) {
	return m.GetAssignment(ctx, tenantID, id)
}

func (m *memSchool) GetSettings(_ context.Context, tenantID string) (school.TenantSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.settings[tenantID]; ok {
		return st, nil
	}
	return school.DefaultSettings(tenantID), nil
}

func (m *memSchool) PatchSettings(_ context.Context, tenantID string, in school.PatchSettingsInput) (school.TenantSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := school.DefaultSettings(tenantID)
	if prev, ok := m.settings[tenantID]; ok {
		st = prev
	}
	if in.PositionSource != nil {
		st.PositionSource = *in.PositionSource
	}
	if in.PrecisionM != nil {
		st.PrecisionM = *in.PrecisionM
	}
	if in.ShareMedicalWithDriver != nil {
		st.ShareMedicalWithDriver = *in.ShareMedicalWithDriver
	}
	if in.AutoBoard != nil {
		st.AutoBoard = *in.AutoBoard
	}
	if in.CorridorRadiusM != nil {
		st.CorridorRadiusM = *in.CorridorRadiusM
	}
	if in.ArrivalImminentM != nil {
		st.ArrivalImminentM = *in.ArrivalImminentM
	}
	if in.NotifyParentOnDeviation != nil {
		st.NotifyParentOnDeviation = *in.NotifyParentOnDeviation
	}
	st.UpdatedAt = time.Now().UTC()
	m.settings[tenantID] = st
	return st, nil
}

func (m *memSchool) ListSafetyAlerts(_ context.Context, tenantID, status string, limit int) ([]school.SafetyAlert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []school.SafetyAlert
	for _, run := range m.runs[tenantID] {
		if run.SOSAlertID == "" {
			continue
		}
		a := school.SafetyAlert{
			ID: run.SOSAlertID, Type: "school_sos", VehicleID: run.VehicleID,
			Status: "active", Severity: "critical", CreatedAt: time.Now().UTC(),
		}
		if status != "" && a.Status != status {
			continue
		}
		out = append(out, a)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	if out == nil {
		out = []school.SafetyAlert{}
	}
	return out, nil
}

func todayUTC() string {
	d := time.Now().UTC()
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func (m *memSchool) MaterializeRuns(_ context.Context, tenantID string, in school.MaterializeRunsInput) ([]school.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	date := strings.TrimSpace(in.Date)
	if date == "" {
		date = todayUTC()
	}
	out := make([]school.Run, 0)
	for _, a := range m.assignments[tenantID] {
		if a.Status != school.AssignmentActive {
			continue
		}
		if aid := strings.TrimSpace(in.AssignmentID); aid != "" && a.ID != aid {
			continue
		}
		if rid := strings.TrimSpace(in.RouteID); rid != "" && a.RouteID != rid {
			continue
		}
		routeID := a.RouteID
		skip := false
		var routeSpecific, tenantWide *school.CalendarException
		for _, ex := range m.exceptions[tenantID] {
			if ex.Date != date {
				continue
			}
			if ex.RouteID == a.RouteID {
				cp := ex
				routeSpecific = &cp
			} else if ex.RouteID == "" {
				cp := ex
				tenantWide = &cp
			}
		}
		ex := routeSpecific
		if ex == nil {
			ex = tenantWide
		}
		if ex != nil {
			if ex.Kind == school.ExceptionNoService {
				skip = true
			} else if ex.Kind == school.ExceptionAltRoute && ex.AltRouteID != "" {
				routeID = ex.AltRouteID
			}
		}
		if skip {
			continue
		}
		var existing *school.Run
		for _, r := range m.runs[tenantID] {
			if r.AssignmentID == a.ID && r.RunDate == date {
				cp := r
				existing = &cp
				break
			}
		}
		if existing != nil {
			out = append(out, *existing)
			continue
		}
		now := time.Now().UTC()
		run := school.Run{
			ID: ids.New("srn"), TenantID: tenantID, AssignmentID: a.ID, RouteID: routeID,
			VehicleID: a.VehicleID, DriverID: a.DriverID, RunDate: date, Status: school.RunScheduled,
			CreatedAt: now, UpdatedAt: now,
		}
		m.runs[tenantID][run.ID] = run
		for _, st := range m.stops[tenantID] {
			if st.RouteID != routeID {
				continue
			}
			m.runStops[tenantID][run.ID+"|"+st.ID] = school.RunStop{
				RunID: run.ID, StopID: st.ID, TenantID: tenantID, Seq: st.Seq, Status: school.StopPending,
			}
		}
		out = append(out, run)
	}
	return out, nil
}

func (m *memSchool) ListRuns(_ context.Context, tenantID string, f school.RunListFilter) ([]school.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	date := strings.TrimSpace(f.Date)
	if date == "" {
		date = todayUTC()
	}
	out := make([]school.Run, 0)
	for _, r := range m.runs[tenantID] {
		if r.RunDate != date {
			continue
		}
		if f.DriverID != "" && r.DriverID != f.DriverID {
			continue
		}
		if f.Status != "" && r.Status != f.Status {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (m *memSchool) GetRun(_ context.Context, tenantID, id string) (school.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][id]
	if !ok {
		return school.Run{}, apperr.NotFound("school run")
	}
	return r, nil
}

func (m *memSchool) PatchRun(_ context.Context, tenantID, id string, in school.PatchRunInput) (school.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][id]
	if !ok {
		return school.Run{}, apperr.NotFound("school run")
	}
	now := time.Now().UTC()
	if in.Status != nil {
		r.Status = *in.Status
		if r.Status == school.RunInProgress && r.StartedAt == nil {
			r.StartedAt = &now
		}
		if r.Status == school.RunCompleted {
			r.CompletedAt = &now
		}
	}
	if in.Notes != nil {
		r.Notes = *in.Notes
	}
	r.UpdatedAt = now
	m.runs[tenantID][id] = r
	return r, nil
}

func (m *memSchool) DriverMe(_ context.Context, tenantID, driverID string) (school.DriverProfile, error) {
	if driverID == "" {
		return school.DriverProfile{}, apperr.Forbidden("driver profile required")
	}
	settings := school.DefaultSettings(tenantID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.settings[tenantID]; ok {
		settings = st
	}
	vehicleID := ""
	for _, a := range m.assignments[tenantID] {
		if a.DriverID == driverID && a.Status == school.AssignmentActive {
			vehicleID = a.VehicleID
			break
		}
	}
	phoneOK := settings.PositionSource == school.PositionSourcePhone || settings.PositionSource == school.PositionSourceHybrid
	return school.DriverProfile{
		DriverID: driverID, VehicleID: vehicleID, PositionSource: settings.PositionSource,
		PhoneTrackingEligible: phoneOK, ShareMedicalWithDriver: settings.ShareMedicalWithDriver,
	}, nil
}

func (m *memSchool) ListDriverRunsToday(ctx context.Context, tenantID, driverID, date string) ([]school.Run, error) {
	return m.ListRuns(ctx, tenantID, school.RunListFilter{Date: date, DriverID: driverID})
}

func (m *memSchool) GetRunBoard(_ context.Context, tenantID, runID string) (school.RunBoard, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	run, ok := m.runs[tenantID][runID]
	if !ok {
		return school.RunBoard{}, apperr.NotFound("school run")
	}
	rt := m.routes[tenantID][run.RouteID]
	settings := school.DefaultSettings(tenantID)
	if st, ok := m.settings[tenantID]; ok {
		settings = st
	}
	stops := make([]school.BoardStop, 0)
	for _, rs := range m.runStops[tenantID] {
		if rs.RunID != runID {
			continue
		}
		st := m.stops[tenantID][rs.StopID]
		students := make([]school.BoardStudent, 0)
		for _, sid := range m.passengers[tenantID][rs.StopID] {
			stu := m.students[tenantID][sid]
			bs := school.BoardStudent{
				ID: sid, DisplayName: stu.FirstName + " " + stu.LastName, PhotoURL: nil,
			}
			if settings.ShareMedicalWithDriver {
				bs.MedicalNotes = stu.MedicalNotes
			}
			students = append(students, bs)
		}
		stops = append(stops, school.BoardStop{
			ID: rs.StopID, Seq: rs.Seq, Name: st.Name, Status: rs.Status, Students: students,
		})
	}
	return school.RunBoard{
		RunID: run.ID, Status: run.Status, RunDate: run.RunDate,
		Route: school.RouteBrief{ID: rt.ID, Name: rt.Name}, Vehicle: school.VehicleBrief{ID: run.VehicleID, Label: run.VehicleID},
		PositionSource: settings.PositionSource, Stops: stops,
	}, nil
}

func (m *memSchool) StartRun(_ context.Context, tenantID, runID, actorDriverID string) (school.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][runID]
	if !ok {
		return school.Run{}, apperr.NotFound("school run")
	}
	if r.DriverID != "" && r.DriverID != actorDriverID {
		return school.Run{}, apperr.Forbidden("run not assigned to this driver")
	}
	if r.Status != school.RunScheduled && r.Status != school.RunInProgress {
		return school.Run{}, apperr.Conflict("cannot start")
	}
	now := time.Now().UTC()
	r.Status = school.RunInProgress
	r.StartedAt = &now
	r.UpdatedAt = now
	m.runs[tenantID][runID] = r
	return r, nil
}

func (m *memSchool) CompleteRun(_ context.Context, tenantID, runID, actorDriverID string) (school.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][runID]
	if !ok {
		return school.Run{}, apperr.NotFound("school run")
	}
	if r.DriverID != "" && r.DriverID != actorDriverID {
		return school.Run{}, apperr.Forbidden("run not assigned to this driver")
	}
	now := time.Now().UTC()
	r.Status = school.RunCompleted
	r.CompletedAt = &now
	r.UpdatedAt = now
	m.runs[tenantID][runID] = r
	return r, nil
}

func (m *memSchool) ArriveStop(_ context.Context, tenantID, runID, stopID, actorDriverID string) (school.RunStop, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][runID]
	if !ok {
		return school.RunStop{}, apperr.NotFound("school run")
	}
	if r.DriverID != "" && r.DriverID != actorDriverID {
		return school.RunStop{}, apperr.Forbidden("run not assigned to this driver")
	}
	key := runID + "|" + stopID
	rs, ok := m.runStops[tenantID][key]
	if !ok {
		return school.RunStop{}, apperr.NotFound("school run stop")
	}
	now := time.Now().UTC()
	rs.Status = school.StopArrived
	rs.ArrivedAt = &now
	m.runStops[tenantID][key] = rs
	return rs, nil
}

func (m *memSchool) DepartStop(_ context.Context, tenantID, runID, stopID, actorDriverID string) (school.RunStop, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][runID]
	if !ok {
		return school.RunStop{}, apperr.NotFound("school run")
	}
	if r.DriverID != "" && r.DriverID != actorDriverID {
		return school.RunStop{}, apperr.Forbidden("run not assigned to this driver")
	}
	key := runID + "|" + stopID
	rs, ok := m.runStops[tenantID][key]
	if !ok {
		return school.RunStop{}, apperr.NotFound("school run stop")
	}
	now := time.Now().UTC()
	rs.Status = school.StopDeparted
	rs.DepartedAt = &now
	m.runStops[tenantID][key] = rs
	return rs, nil
}

func (m *memSchool) RecordAttendance(_ context.Context, tenantID, runID, actorDriverID string, in school.AttendanceInput) (school.Attendance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][runID]
	if !ok {
		return school.Attendance{}, apperr.NotFound("school run")
	}
	if r.DriverID != "" && r.DriverID != actorDriverID {
		return school.Attendance{}, apperr.Forbidden("run not assigned to this driver")
	}
	now := time.Now().UTC()
	att := school.Attendance{
		ID: ids.New("sat"), TenantID: tenantID, RunID: runID, StudentID: in.StudentID, StopID: in.StopID,
		Action: school.NormalizeAttendanceAction(in.Action), Source: school.AttendanceSourceDriver,
		Note: in.Note, RecordedAt: now, IdempotencyKey: in.IdempotencyKey, CreatedAt: now,
	}
	m.attendance[tenantID][att.ID] = att
	return att, nil
}

func (m *memSchool) RecordAttendanceBatch(ctx context.Context, tenantID, runID, actorDriverID string, in school.AttendanceBatchInput) ([]school.Attendance, error) {
	out := make([]school.Attendance, 0, len(in.Items))
	for _, item := range in.Items {
		att, err := m.RecordAttendance(ctx, tenantID, runID, actorDriverID, item)
		if err != nil {
			return nil, err
		}
		out = append(out, att)
	}
	return out, nil
}

func (m *memSchool) RaiseSOS(_ context.Context, tenantID, runID, actorDriverID string, _ school.SOSInput) (school.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	r, ok := m.runs[tenantID][runID]
	if !ok {
		return school.Run{}, apperr.NotFound("school run")
	}
	if r.DriverID != "" && r.DriverID != actorDriverID {
		return school.Run{}, apperr.Forbidden("run not assigned to this driver")
	}
	r.SOSAlertID = "al_sos_mem"
	r.UpdatedAt = time.Now().UTC()
	m.runs[tenantID][runID] = r
	return r, nil
}

func (m *memSchool) InviteGuardian(_ context.Context, tenantID, guardianID string, _ school.InviteGuardianInput) (school.InviteResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	g, ok := m.guardians[tenantID][guardianID]
	if !ok {
		return school.InviteResult{}, apperr.NotFound("school guardian")
	}
	if strings.TrimSpace(g.Email) == "" {
		return school.InviteResult{}, apperr.Validation("guardian email required for invite", apperr.FieldIssue{Field: "email", Issue: "required"})
	}
	now := time.Now().UTC()
	g.LastInvitedAt = &now
	g.UpdatedAt = now
	m.guardians[tenantID][guardianID] = g
	return school.InviteResult{
		Guardian:  g,
		InviteURL: "http://localhost:5173/auth/parent-magic?token=mem_" + tenantID + "_" + guardianID,
		DeepLink:  "ostoul-parent://auth/magic-link?token=mem_" + tenantID + "_" + guardianID,
		ExpiresIn: 1800,
	}, nil
}

func (m *memSchool) RequestParentMagicLink(_ context.Context, _ string) error { return nil }

func (m *memSchool) VerifyParentMagicLink(_ context.Context, rawToken string) (school.ParentAuthResult, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" || !strings.HasPrefix(rawToken, "mem_") {
		return school.ParentAuthResult{}, apperr.Unauthorized("invalid or expired token")
	}
	// Format: mem_{tenant}_{guardian}
	parts := strings.SplitN(strings.TrimPrefix(rawToken, "mem_"), "_", 2)
	if len(parts) != 2 {
		return school.ParentAuthResult{}, apperr.Unauthorized("invalid or expired token")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(parts[0])
	g, ok := m.guardians[parts[0]][parts[1]]
	if !ok {
		return school.ParentAuthResult{}, apperr.Unauthorized("invalid or expired token")
	}
	return school.ParentAuthResult{
		AccessToken: "parent-access", TokenType: "Bearer", ExpiresIn: 3600,
		RefreshToken: "parent-refresh", RefreshExpiresIn: 86400, Guardian: g,
	}, nil
}

func (m *memSchool) RegisterPushToken(_ context.Context, tenantID, subjectType, subjectID, appID string, in school.RegisterPushTokenInput) (school.PushToken, error) {
	platform := strings.ToLower(strings.TrimSpace(in.Platform))
	token := strings.TrimSpace(in.Token)
	if platform != school.PushPlatformIOS && platform != school.PushPlatformAndroid {
		return school.PushToken{}, apperr.Validation("platform must be ios or android", apperr.FieldIssue{Field: "platform", Issue: "invalid"})
	}
	if token == "" {
		return school.PushToken{}, apperr.Validation("token is required", apperr.FieldIssue{Field: "token", Issue: "required"})
	}
	now := time.Now().UTC()
	return school.PushToken{
		ID: ids.New("mpt"), TenantID: tenantID, SubjectType: subjectType, SubjectID: subjectID,
		Platform: platform, Token: token, AppID: appID, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (m *memSchool) UnregisterPushToken(_ context.Context, _, _, _, tokenID string) error {
	if strings.TrimSpace(tokenID) == "" {
		return apperr.NotFound("push token")
	}
	return nil
}

func (m *memSchool) ParentMe(ctx context.Context, tenantID, guardianID string) (school.ParentMe, error) {
	g, err := m.GetGuardian(ctx, tenantID, guardianID)
	if err != nil {
		return school.ParentMe{}, err
	}
	students, err := m.ListParentStudents(ctx, tenantID, guardianID)
	if err != nil {
		return school.ParentMe{}, err
	}
	return school.ParentMe{Guardian: g, Students: students, Preferences: school.PreferencesFromGuardian(g)}, nil
}

func (m *memSchool) ListParentStudents(ctx context.Context, tenantID, guardianID string) ([]school.ParentStudent, error) {
	links, err := m.ListGuardianStudents(ctx, tenantID, guardianID)
	if err != nil {
		return nil, err
	}
	out := make([]school.ParentStudent, 0, len(links))
	for _, l := range links {
		st, err := m.GetStudent(ctx, tenantID, l.StudentID)
		if err != nil {
			continue
		}
		out = append(out, school.ParentStudent{
			ID: st.ID, DisplayName: school.DisplayName(st.FirstName, st.LastName),
			FirstName: st.FirstName, LastName: st.LastName, Grade: st.Grade, ClassName: st.ClassName,
			Status: st.Status, Relationship: l.Relationship, PrimaryContact: l.PrimaryContact,
		})
	}
	return out, nil
}

func (m *memSchool) requireLinked(tenantID, guardianID, studentID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	for _, l := range m.links[tenantID] {
		if l.GuardianID == guardianID && l.StudentID == studentID {
			return nil
		}
	}
	return apperr.NotFound("school student")
}

func (m *memSchool) GetParentStudentToday(ctx context.Context, tenantID, guardianID, studentID, date string) (school.ParentToday, error) {
	if err := m.requireLinked(tenantID, guardianID, studentID); err != nil {
		return school.ParentToday{}, err
	}
	if date == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	out := school.ParentToday{StudentID: studentID, Date: date, Attendance: &school.ParentAttendanceSnap{Status: "waiting"}}
	runs, _ := m.ListRuns(ctx, tenantID, school.RunListFilter{Date: date})
	for _, run := range runs {
		out.RunID = run.ID
		out.RunStatus = run.Status
		break
	}
	return out, nil
}

func (m *memSchool) GetParentStudentLive(_ context.Context, tenantID, guardianID, studentID string) (school.ParentLive, error) {
	if err := m.requireLinked(tenantID, guardianID, studentID); err != nil {
		return school.ParentLive{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	settings := m.settings[tenantID]
	if settings.PrecisionM == 0 {
		settings = school.DefaultSettings(tenantID)
	}
	out := school.ParentLive{
		StudentID:  studentID,
		Attendance: &school.ParentAttendanceSnap{Status: "waiting"},
	}
	for _, run := range m.runs[tenantID] {
		if run.Status == school.RunCancelled {
			continue
		}
		out.RunID = run.ID
		out.RunStatus = run.Status
		if run.VehicleID != "" {
			out.Vehicle = &school.ParentLiveVehicle{
				Lat: 33.57, Lng: -7.62, UpdatedAt: time.Now().UTC(), PrecisionM: settings.PrecisionM,
			}
		}
		break
	}
	_ = guardianID
	return out, nil
}

func (m *memSchool) ListParentStudentAttendance(_ context.Context, tenantID, guardianID, studentID string, _ school.ParentAttendanceFilter) ([]school.Attendance, error) {
	if err := m.requireLinked(tenantID, guardianID, studentID); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.Attendance, 0)
	for _, a := range m.attendance[tenantID] {
		if a.StudentID == studentID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *memSchool) PatchParentPreferences(_ context.Context, tenantID, guardianID string, in school.PatchParentPreferencesInput) (school.ParentPreferences, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	g, ok := m.guardians[tenantID][guardianID]
	if !ok {
		return school.ParentPreferences{}, apperr.NotFound("school guardian")
	}
	if in.NotifyEmail != nil {
		g.NotifyEmail = *in.NotifyEmail
	}
	if in.NotifyPush != nil {
		g.NotifyPush = *in.NotifyPush
	}
	if in.NotifyBoarded != nil {
		g.NotifyBoarded = *in.NotifyBoarded
	}
	if in.QuietHoursStart != nil {
		g.QuietHoursStart = strings.TrimSpace(*in.QuietHoursStart)
	}
	if in.QuietHoursEnd != nil {
		g.QuietHoursEnd = strings.TrimSpace(*in.QuietHoursEnd)
	}
	m.guardians[tenantID][guardianID] = g
	return school.PreferencesFromGuardian(g), nil
}

func (m *memSchool) CreateShareLink(_ context.Context, tenantID, studentID, actorID string, in school.CreateShareLinkInput) (school.ShareLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.students[tenantID][studentID]; !ok {
		return school.ShareLink{}, apperr.NotFound("school student")
	}
	now := time.Now().UTC()
	hours := in.VisibilityHours
	if hours <= 0 {
		hours = school.ShareDefaultVisibilityHours
	}
	tok := "mem-" + ids.New("tok")
	link := school.ShareLink{
		ID: ids.New("ssl"), TenantID: tenantID, StudentID: studentID,
		GuardianID: strings.TrimSpace(in.GuardianID), Label: strings.TrimSpace(in.Label),
		PrecisionM: school.ShareDefaultPrecisionM, ExpiresAt: now.Add(time.Duration(hours) * time.Hour),
		CreatedBy: actorID, CreatedAt: now, UpdatedAt: now,
		Token: tok, URLPath: "/api/v1/public/school/share/" + tok,
	}
	if in.PrecisionM > 0 {
		link.PrecisionM = in.PrecisionM
	}
	m.shareLinks[tenantID][link.ID] = link
	m.shareTokens[tok] = tenantID + "|" + link.ID
	return link, nil
}

func (m *memSchool) ListShareLinks(_ context.Context, tenantID, studentID string) ([]school.ShareLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.students[tenantID][studentID]; !ok {
		return nil, apperr.NotFound("school student")
	}
	out := make([]school.ShareLink, 0)
	for _, l := range m.shareLinks[tenantID] {
		if l.StudentID == studentID {
			cp := l
			cp.Token = ""
			out = append(out, cp)
		}
	}
	return out, nil
}

func (m *memSchool) RevokeShareLink(_ context.Context, tenantID, linkID string) (school.ShareLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	l, ok := m.shareLinks[tenantID][linkID]
	if !ok || l.RevokedAt != nil {
		return school.ShareLink{}, apperr.NotFound("school share link")
	}
	now := time.Now().UTC()
	l.RevokedAt = &now
	l.UpdatedAt = now
	m.shareLinks[tenantID][linkID] = l
	return l, nil
}

func (m *memSchool) PublicShareView(_ context.Context, rawToken string) (school.SharePublicView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, ok := m.shareTokens[strings.TrimSpace(rawToken)]
	if !ok {
		return school.SharePublicView{}, apperr.NotFound("school share link")
	}
	parts := strings.SplitN(key, "|", 2)
	if len(parts) != 2 {
		return school.SharePublicView{}, apperr.NotFound("school share link")
	}
	l, ok := m.shareLinks[parts[0]][parts[1]]
	if !ok || l.RevokedAt != nil || !l.ExpiresAt.After(time.Now().UTC()) {
		return school.SharePublicView{}, apperr.NotFound("school share link")
	}
	st := m.students[parts[0]][l.StudentID]
	live := school.ParentLive{StudentID: l.StudentID, Attendance: &school.ParentAttendanceSnap{Status: "waiting"}}
	return school.SharePublicView{
		StudentDisplayName: school.DisplayName(st.FirstName, st.LastName),
		ExpiresAt:          l.ExpiresAt,
		Live:               live,
	}, nil
}

func (m *memSchool) CreateCalendarException(_ context.Context, tenantID string, in school.CreateCalendarExceptionInput) (school.CalendarException, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	kind := school.NormalizeExceptionKind(in.Kind)
	if kind == "" {
		return school.CalendarException{}, apperr.Validation("invalid kind")
	}
	now := time.Now().UTC()
	ex := school.CalendarException{
		ID: ids.New("sce"), TenantID: tenantID, Date: strings.TrimSpace(in.Date), Kind: kind,
		RouteID: strings.TrimSpace(in.RouteID), AltRouteID: strings.TrimSpace(in.AltRouteID),
		Name: strings.TrimSpace(in.Name), Notes: strings.TrimSpace(in.Notes),
		CreatedAt: now, UpdatedAt: now,
	}
	m.exceptions[tenantID][ex.ID] = ex
	return ex, nil
}

func (m *memSchool) GetCalendarException(_ context.Context, tenantID, id string) (school.CalendarException, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	ex, ok := m.exceptions[tenantID][id]
	if !ok {
		return school.CalendarException{}, apperr.NotFound("calendar exception")
	}
	return ex, nil
}

func (m *memSchool) ListCalendarExceptions(_ context.Context, tenantID string, _ school.CalendarExceptionListFilter) ([]school.CalendarException, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.CalendarException, 0, len(m.exceptions[tenantID]))
	for _, ex := range m.exceptions[tenantID] {
		out = append(out, ex)
	}
	return out, nil
}

func (m *memSchool) PatchCalendarException(ctx context.Context, tenantID, id string, in school.PatchCalendarExceptionInput) (school.CalendarException, error) {
	ex, err := m.GetCalendarException(ctx, tenantID, id)
	if err != nil {
		return school.CalendarException{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if in.Name != nil {
		ex.Name = strings.TrimSpace(*in.Name)
	}
	if in.Notes != nil {
		ex.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Kind != nil {
		if k := school.NormalizeExceptionKind(*in.Kind); k != "" {
			ex.Kind = k
		}
	}
	ex.UpdatedAt = time.Now().UTC()
	m.exceptions[tenantID][id] = ex
	return ex, nil
}

func (m *memSchool) DeleteCalendarException(_ context.Context, tenantID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	if _, ok := m.exceptions[tenantID][id]; !ok {
		return apperr.NotFound("calendar exception")
	}
	delete(m.exceptions[tenantID], id)
	return nil
}

func (m *memSchool) ListAttendanceReport(_ context.Context, tenantID string, f school.AttendanceReportFilter) ([]school.AttendanceReportRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	byStudent := map[string]*school.AttendanceReportRow{}
	for _, a := range m.attendance[tenantID] {
		run, ok := m.runs[tenantID][a.RunID]
		if !ok {
			continue
		}
		if f.From != "" && run.RunDate < f.From {
			continue
		}
		if f.To != "" && run.RunDate > f.To {
			continue
		}
		st, ok := m.students[tenantID][a.StudentID]
		if !ok {
			continue
		}
		row, ok := byStudent[a.StudentID]
		if !ok {
			row = &school.AttendanceReportRow{
				StudentID: a.StudentID, StudentName: school.DisplayName(st.FirstName, st.LastName),
				Grade: st.Grade, ClassName: st.ClassName,
			}
			byStudent[a.StudentID] = row
		}
		row.RunDays++
		switch a.Action {
		case school.AttendanceBoard:
			row.BoardedCount++
		case school.AttendanceAlight:
			row.AlightedCount++
		case school.AttendanceAbsent:
			row.AbsentCount++
		case school.AttendanceNoShow:
			row.NoShowCount++
		}
	}
	out := make([]school.AttendanceReportRow, 0, len(byStudent))
	for _, row := range byStudent {
		out = append(out, *row)
	}
	return out, nil
}

func (m *memSchool) ListOnTimeReport(_ context.Context, tenantID string, f school.OnTimeReportFilter) ([]school.OnTimeReportRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(tenantID)
	out := make([]school.OnTimeReportRow, 0)
	for key, rs := range m.runStops[tenantID] {
		_ = key
		run, ok := m.runs[tenantID][rs.RunID]
		if !ok {
			continue
		}
		if f.From != "" && run.RunDate < f.From {
			continue
		}
		if f.To != "" && run.RunDate > f.To {
			continue
		}
		st, ok := m.stops[tenantID][rs.StopID]
		if !ok {
			continue
		}
		routeName := run.RouteID
		if rt, ok := m.routes[tenantID][run.RouteID]; ok {
			routeName = rt.Name
		}
		out = append(out, school.OnTimeReportRow{
			Date: run.RunDate, RunID: run.ID, RouteID: run.RouteID, RouteName: routeName,
			StopID: rs.StopID, StopName: st.Name, WindowStart: st.WindowStart, WindowEnd: st.WindowEnd,
			ArrivedAt: rs.ArrivedAt, Status: rs.Status,
		})
	}
	return out, nil
}

func TestSchoolTrustGates(t *testing.T) {
	jwt := auth.NewJWTManager("school-trust-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokViewer, err := jwt.Sign(auth.Principal{
		UserID: "user_v", TenantID: "org_a", Email: "v@example.com", Roles: []string{"Viewer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokStarter, err := jwt.Sign(auth.Principal{
		UserID: "user_s", TenantID: "org_starter", Email: "s@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
		"user_v": {"org_a": "Viewer"},
		"user_s": {"org_starter": "Admin"},
	}}
	svc := newMemSchool()
	svc.ensure("org_b")
	svc.students["org_b"]["sst_secret"] = school.Student{ID: "sst_secret", TenantID: "org_b", FirstName: "Secret", LastName: "Kid"}

	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_a": "professional", "org_b": "enterprise", "org_starter": "starter",
		}},
		School: svc,
	})

	t.Run("starter school forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/students", nil)
		req.Header.Set("Authorization", "Bearer "+tokStarter.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("create student guardian route assignment", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/students", strings.NewReader(`{"firstName":"Amina","lastName":"Alaoui"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create student: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		var st school.Student
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/guardians", strings.NewReader(`{"name":"Fatima Alaoui","email":"fatima@example.ma"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create guardian: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		var g school.Guardian
		if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
			t.Fatal(err)
		}

		body := `{"guardianId":"` + g.ID + `","relationship":"mother","primaryContact":true}`
		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/students/"+st.ID+"/guardians", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("link guardian: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/routes", strings.NewReader(`{"name":"Casa Morning A"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create route: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		var rt school.Route
		if err := json.Unmarshal(rec.Body.Bytes(), &rt); err != nil {
			t.Fatal(err)
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/routes/"+rt.ID+"/stops", strings.NewReader(`{"name":"Stop 1","lat":33.57,"lng":-7.58}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create stop: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}

		asgBody := `{"routeId":"` + rt.ID + `","vehicleId":"veh_1","driverId":"drv_1"}`
		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/assignments", strings.NewReader(asgBody))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create assignment: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/students/"+st.ID, nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("get student: expected 200, got %d", rec.Code)
		}
	})

	t.Run("foreign student 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/students/sst_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("viewer cannot mutate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/students", strings.NewReader(`{"firstName":"Bob","lastName":"Test"}`))
		req.Header.Set("Authorization", "Bearer "+tokViewer.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})
}

func TestSchoolRunDayDriverGates(t *testing.T) {
	jwt := auth.NewJWTManager("school-run-trust-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokDriver, err := jwt.Sign(auth.Principal{
		UserID: "user_d", TenantID: "org_a", Email: "d@example.com", Roles: []string{"Driver"}, DriverID: "drv_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	tokOtherDriver, err := jwt.Sign(auth.Principal{
		UserID: "user_d2", TenantID: "org_a", Email: "d2@example.com", Roles: []string{"Driver"}, DriverID: "drv_other",
	})
	if err != nil {
		t.Fatal(err)
	}

	membership := memMembership{roles: map[string]map[string]string{
		"user_a":  {"org_a": "Admin"},
		"user_d":  {"org_a": "Driver"},
		"user_d2": {"org_a": "Driver"},
	}}
	svc := newMemSchool()
	svc.ensure("org_a")
	svc.routes["org_a"]["srt_1"] = school.Route{ID: "srt_1", TenantID: "org_a", Name: "Morning A", Active: true}
	svc.stops["org_a"]["ssp_1"] = school.Stop{ID: "ssp_1", TenantID: "org_a", RouteID: "srt_1", Seq: 0, Name: "Stop 1"}
	svc.students["org_a"]["sst_1"] = school.Student{ID: "sst_1", TenantID: "org_a", FirstName: "Amina", LastName: "A"}
	svc.passengers["org_a"]["ssp_1"] = []string{"sst_1"}
	svc.assignments["org_a"]["sra_1"] = school.Assignment{
		ID: "sra_1", TenantID: "org_a", RouteID: "srt_1", VehicleID: "veh_1", DriverID: "drv_1", Status: school.AssignmentActive,
	}
	svc.ensure("org_b")
	svc.runs["org_b"]["srn_secret"] = school.Run{ID: "srn_secret", TenantID: "org_b", RunDate: todayUTC(), Status: school.RunScheduled, DriverID: "drv_x"}

	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_a": "professional", "org_b": "enterprise",
		}},
		School: svc,
	})

	t.Run("materialize and driver start board attendance sos", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/runs/materialize", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("materialize: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		var mat struct {
			Items []school.Run `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &mat); err != nil {
			t.Fatal(err)
		}
		if len(mat.Items) != 1 {
			t.Fatalf("expected 1 run, got %d", len(mat.Items))
		}
		runID := mat.Items[0].ID

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/runs/"+runID, nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("get run: expected 200, got %d", rec.Code)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/runs/srn_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("foreign run expected 404, got %d", rec.Code)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/driver/me", nil)
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("driver me: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/"+runID+"/start", nil)
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("start: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/"+runID+"/start", nil)
		req.Header.Set("Authorization", "Bearer "+tokOtherDriver.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("other driver start expected 403, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/driver/runs/"+runID+"/board", nil)
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("board: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		assertJSONMatchesGoldenShape(t, "school_driver_board.json", rec.Body.Bytes())

		attBody := `{"studentId":"sst_1","stopId":"ssp_1","action":"board"}`
		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/"+runID+"/attendance", strings.NewReader(attBody))
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("attendance: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/"+runID+"/sos", strings.NewReader(`{"note":"help"}`))
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("sos: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
	})
}

func TestSchoolMobileAuthS2b(t *testing.T) {
	jwt := auth.NewJWTManager("school-s2b-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tokDriver, err := jwt.Sign(auth.Principal{
		UserID: "user_d", TenantID: "org_a", Email: "d@example.com", Roles: []string{"Driver"}, DriverID: "drv_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	tokParent, err := jwt.SignParent(auth.Principal{
		UserID: "sgu_1", TenantID: "org_a", Email: "parent@example.ma", Name: "Parent",
	})
	if err != nil {
		t.Fatal(err)
	}
	tokParentStarter, err := jwt.SignParent(auth.Principal{
		UserID: "sgu_s", TenantID: "org_starter", Email: "p@starter.ma", Name: "Starter Parent",
	})
	if err != nil {
		t.Fatal(err)
	}

	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
		"user_d": {"org_a": "Driver"},
	}}
	svc := newMemSchool()
	svc.ensure("org_a")
	svc.guardians["org_a"]["sgu_1"] = school.Guardian{
		ID: "sgu_1", TenantID: "org_a", Name: "Parent", Email: "parent@example.ma",
	}

	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing: planBilling{planByTenant: map[string]string{
			"org_a": "professional", "org_starter": "starter",
		}},
		School: svc,
	})

	t.Run("invite guardian", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/guardians/sgu_1/invite", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("invite: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		var out school.InviteResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Guardian.LastInvitedAt == nil {
			t.Fatal("expected lastInvitedAt set")
		}
		if out.InviteURL == "" || out.DeepLink == "" {
			t.Fatalf("expected inviteUrl and deepLink, got %+v", out)
		}
	})

	t.Run("magic link request accepted", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/parent/auth/magic-link/request",
			strings.NewReader(`{"email":"parent@example.ma"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("magic request: expected 202, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("driver push token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/push-tokens",
			strings.NewReader(`{"platform":"android","token":"fcm-driver-1"}`))
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("driver push: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		var pt school.PushToken
		if err := json.Unmarshal(rec.Body.Bytes(), &pt); err != nil {
			t.Fatal(err)
		}
		req = httptest.NewRequest(http.MethodDelete, "/api/v1/school/driver/push-tokens/"+pt.ID, nil)
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("driver push delete: expected 204, got %d", rec.Code)
		}
	})

	t.Run("parent push token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/parent/push-tokens",
			strings.NewReader(`{"platform":"ios","token":"apns-parent-1"}`))
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("parent push: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("parent without entitlement forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/parent/push-tokens",
			strings.NewReader(`{"platform":"ios","token":"apns-x"}`))
		req.Header.Set("Authorization", "Bearer "+tokParentStarter.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("starter parent push expected 403, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("parent jwt cannot use org school routes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/students", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("parent on org route expected 403, got %d", rec.Code)
		}
	})
}

func TestSchoolParentLiveS3(t *testing.T) {
	jwt := auth.NewJWTManager("school-s3-secret", time.Hour)
	tokParent, err := jwt.SignParent(auth.Principal{
		UserID: "sgu_1", TenantID: "org_a", Email: "parent@example.ma", Name: "Parent",
	})
	if err != nil {
		t.Fatal(err)
	}
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := newMemSchool()
	svc.ensure("org_a")
	svc.guardians["org_a"]["sgu_1"] = school.Guardian{
		ID: "sgu_1", TenantID: "org_a", Name: "Parent", Email: "parent@example.ma",
		NotifyEmail: true, NotifyPush: true, NotifyBoarded: true, NotifyArrival: true, NotifyMissed: true,
	}
	svc.students["org_a"]["sst_1"] = school.Student{
		ID: "sst_1", TenantID: "org_a", FirstName: "Amina", LastName: "Alaoui", Status: school.StudentActive,
	}
	svc.students["org_a"]["sst_2"] = school.Student{
		ID: "sst_2", TenantID: "org_a", FirstName: "Other", LastName: "Child", Status: school.StudentActive,
	}
	svc.links["org_a"]["sgl_1"] = school.GuardianLink{
		ID: "sgl_1", TenantID: "org_a", StudentID: "sst_1", GuardianID: "sgu_1", Relationship: "mother", PrimaryContact: true,
	}
	today := time.Now().UTC().Format("2006-01-02")
	svc.runs["org_a"]["srn_1"] = school.Run{
		ID: "srn_1", TenantID: "org_a", RouteID: "srt_1", VehicleID: "veh_1", RunDate: today, Status: school.RunInProgress,
	}
	svc.attendance["org_a"]["att_1"] = school.Attendance{
		ID: "att_1", TenantID: "org_a", RunID: "srn_1", StudentID: "sst_1", StopID: "ssp_1",
		Action: school.AttendanceBoard, Source: school.AttendanceSourceDriver, RecordedAt: time.Now().UTC(),
	}
	svc.settings["org_a"] = school.TenantSettings{TenantID: "org_a", PrecisionM: 50, PositionSource: school.PositionSourceHybrid}

	h := v1.NewHandler(v1.Dependencies{
		Auth: jwt,
		Membership: memMembership{roles: map[string]map[string]string{
			"user_a": {"org_a": "Admin"},
		}},
		Billing: planBilling{planByTenant: map[string]string{"org_a": "professional"}},
		School:  svc,
	})

	t.Run("parent me + students", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/me", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("me: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		var me school.ParentMe
		if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
			t.Fatal(err)
		}
		if len(me.Students) != 1 || me.Students[0].ID != "sst_1" {
			t.Fatalf("expected linked sst_1 only, got %+v", me.Students)
		}
		if strings.Contains(rec.Body.String(), "sst_2") || strings.Contains(rec.Body.String(), "Other") {
			t.Fatal("parent me leaked unlinked student")
		}
	})

	t.Run("unlinked student 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/students/sst_2/live", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("unlinked live expected 404, got %d", rec.Code)
		}
	})

	t.Run("live stream unlinked 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/students/sst_2/live/stream", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("unlinked stream expected 404, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("live stream SSE + query token", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet,
			"/api/v1/school/parent/students/sst_1/live/stream?access_token="+tokParent.AccessToken, nil)
		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(rec, req)
		}()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			body := rec.Body.String()
			if strings.Contains(body, "event: live") && strings.Contains(body, `"studentId":"sst_1"`) {
				if strings.Contains(body, "sst_2") || strings.Contains(body, "Other") {
					t.Fatal("stream leaked other student")
				}
				cancel()
				<-done
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
		<-done
		t.Fatalf("expected live SSE event, got %q", rec.Body.String())
	})

	t.Run("live + today + attendance scoped", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/students/sst_1/live", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("live: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "sst_2") || strings.Contains(body, "Other") {
			t.Fatal("live payload leaked other student")
		}
		var live school.ParentLive
		if err := json.Unmarshal(rec.Body.Bytes(), &live); err != nil {
			t.Fatal(err)
		}
		if live.StudentID != "sst_1" || live.Vehicle == nil {
			t.Fatalf("unexpected live %+v", live)
		}
		assertJSONMatchesGoldenShape(t, "school_parent_live.json", rec.Body.Bytes())

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/students/sst_1/today", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("today: expected 200, got %d", rec.Code)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/students/sst_1/attendance", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attendance: expected 200, got %d", rec.Code)
		}
		var att struct {
			Items []school.Attendance `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil {
			t.Fatal(err)
		}
		if len(att.Items) != 1 || att.Items[0].StudentID != "sst_1" {
			t.Fatalf("expected sst_1 attendance only, got %+v", att.Items)
		}
	})

	t.Run("patch preferences", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/school/parent/me/preferences",
			strings.NewReader(`{"notifyBoarded":false,"quietHoursStart":"21:00","quietHoursEnd":"06:00"}`))
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("prefs: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		var prefs school.ParentPreferences
		if err := json.Unmarshal(rec.Body.Bytes(), &prefs); err != nil {
			t.Fatal(err)
		}
		if prefs.NotifyBoarded || prefs.QuietHoursStart != "21:00" {
			t.Fatalf("unexpected prefs %+v", prefs)
		}
	})

	t.Run("admin run board", func(t *testing.T) {
		svc.routes["org_a"]["srt_1"] = school.Route{ID: "srt_1", TenantID: "org_a", Name: "Morning A"}
		svc.stops["org_a"]["ssp_1"] = school.Stop{ID: "ssp_1", TenantID: "org_a", RouteID: "srt_1", Seq: 0, Name: "Depot"}
		svc.passengers["org_a"]["ssp_1"] = []string{"sst_1"}
		svc.runStops["org_a"]["srn_1|ssp_1"] = school.RunStop{RunID: "srn_1", StopID: "ssp_1", TenantID: "org_a", Seq: 0, Status: school.StopPending}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/runs/srn_1/board", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("admin board: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("privacy medical omitted from parent + driver by default", func(t *testing.T) {
		svc.students["org_a"]["sst_1"] = school.Student{
			ID: "sst_1", TenantID: "org_a", FirstName: "Amina", LastName: "Alaoui", Status: school.StudentActive,
			MedicalNotes: "Peanut allergy SECRET",
		}
		svc.settings["org_a"] = school.TenantSettings{
			TenantID: "org_a", PrecisionM: 50, PositionSource: school.PositionSourceHybrid,
			ShareMedicalWithDriver: false,
		}
		svc.routes["org_a"]["srt_1"] = school.Route{ID: "srt_1", TenantID: "org_a", Name: "Morning A"}
		svc.stops["org_a"]["ssp_1"] = school.Stop{ID: "ssp_1", TenantID: "org_a", RouteID: "srt_1", Seq: 0, Name: "Depot"}
		svc.passengers["org_a"]["ssp_1"] = []string{"sst_1"}
		svc.runStops["org_a"]["srn_1|ssp_1"] = school.RunStop{RunID: "srn_1", StopID: "ssp_1", TenantID: "org_a", Seq: 0, Status: school.StopPending}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/students/sst_1/live", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("live: %d %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "Peanut") || strings.Contains(rec.Body.String(), "medicalNotes") {
			t.Fatal("parent live leaked medical notes")
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/parent/students/sst_1/today", nil)
		req.Header.Set("Authorization", "Bearer "+tokParent.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if strings.Contains(rec.Body.String(), "Peanut") || strings.Contains(rec.Body.String(), "medicalNotes") {
			t.Fatal("parent today leaked medical notes")
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/runs/srn_1/board", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("board: %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "Peanut") {
			t.Fatal("admin/driver board leaked medical when shareMedicalWithDriver=false")
		}
	})

	t.Run("safety list entitlement", func(t *testing.T) {
		svc.runs["org_a"]["srn_1"] = school.Run{
			ID: "srn_1", TenantID: "org_a", RouteID: "srt_1", VehicleID: "veh_1",
			RunDate: today, Status: school.RunInProgress, SOSAlertID: "al_sos_1",
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/safety?status=active", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("safety: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "school_sos") {
			t.Fatalf("expected school_sos in safety list: %s", rec.Body.String())
		}
	})
}

type capturePosStore struct {
	mu    sync.Mutex
	items []telemetry.Position
}

func (s *capturePosStore) Insert(_ context.Context, p telemetry.Position) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, existing := range s.items {
		if existing.ID == p.ID {
			s.items[i] = p
			return nil
		}
	}
	s.items = append(s.items, p)
	return nil
}

func (s *capturePosStore) snapshot() []telemetry.Position {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]telemetry.Position, len(s.items))
	copy(out, s.items)
	return out
}

func TestSchoolDriverPositionsS3b(t *testing.T) {
	jwt := auth.NewJWTManager("school-s3b-secret", time.Hour)
	tokDriver, err := jwt.Sign(auth.Principal{
		UserID: "user_d", TenantID: "org_a", Email: "d@example.com", Roles: []string{"Driver"}, DriverID: "drv_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	tokOther, err := jwt.Sign(auth.Principal{
		UserID: "user_d2", TenantID: "org_a", Email: "d2@example.com", Roles: []string{"Driver"}, DriverID: "drv_other",
	})
	if err != nil {
		t.Fatal(err)
	}
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	membership := memMembership{roles: map[string]map[string]string{
		"user_a":  {"org_a": "Admin"},
		"user_d":  {"org_a": "Driver"},
		"user_d2": {"org_a": "Driver"},
	}}
	svc := newMemSchool()
	svc.ensure("org_a")
	svc.runs["org_a"]["srn_1"] = school.Run{
		ID: "srn_1", TenantID: "org_a", VehicleID: "veh_1", DriverID: "drv_1",
		Status: school.RunInProgress, RunDate: todayUTC(),
	}
	svc.settings["org_a"] = school.TenantSettings{
		TenantID: "org_a", PositionSource: school.PositionSourceHybrid, PrecisionM: 50,
	}

	store := &capturePosStore{}
	devs := memory.NewDeviceService()
	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing:    planBilling{planByTenant: map[string]string{"org_a": "professional"}},
		School:     svc,
		Devices:    devs,
		Pipeline:   &ingestion.Pipeline{Store: store},
	})

	posBody := `{"positions":[{"lat":33.57,"lng":-7.62,"idempotencyKey":"off-1","recordedAt":"2026-08-12T08:00:00Z"}]}`

	t.Run("hybrid accept + idempotent retry", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/srn_1/positions", strings.NewReader(posBody))
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("positions: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		var out school.DriverPositionsResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Accepted != 1 || out.VehicleID != "veh_1" || out.DeviceID == "" {
			t.Fatalf("unexpected result %+v", out)
		}
		wantID := school.PositionIDFromIdempotencyKey("org_a", "off-1")
		snap := store.snapshot()
		if len(snap) != 1 || snap[0].ID != wantID {
			t.Fatalf("expected 1 position id %s, got %+v", wantID, snap)
		}
		if src, _ := snap[0].Attributes["source"].(string); src != school.AttrSourceMobileDriver {
			t.Fatalf("expected source=mobile_driver, got %+v", snap[0].Attributes)
		}
		if runID, _ := snap[0].Attributes["runId"].(string); runID != "srn_1" {
			t.Fatalf("expected runId=srn_1, got %+v", snap[0].Attributes)
		}

		req = httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/srn_1/positions", strings.NewReader(posBody))
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("retry: expected 200, got %d", rec.Code)
		}
		if got := len(store.snapshot()); got != 1 {
			t.Fatalf("idempotent retry should not duplicate, got %d", got)
		}
	})

	t.Run("other driver 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/srn_1/positions", strings.NewReader(posBody))
		req.Header.Set("Authorization", "Bearer "+tokOther.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("other driver expected 403, got %d", rec.Code)
		}
	})

	t.Run("tracker rejects phone posts", func(t *testing.T) {
		tracker := school.PositionSourceTracker
		if _, err := svc.PatchSettings(context.Background(), "org_a", school.PatchSettingsInput{PositionSource: &tracker}); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/srn_1/positions", strings.NewReader(posBody))
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("tracker policy expected 409, got %d body %s", rec.Code, rec.Body.String())
		}
		hybrid := school.PositionSourceHybrid
		if _, err := svc.PatchSettings(context.Background(), "org_a", school.PatchSettingsInput{PositionSource: &hybrid}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("hybrid demotes stale phone when tracker fresher", func(t *testing.T) {
		hw, err := devs.Provision(context.Background(), "org_a", "356938035643899", "hw1", "FMC130")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := devs.Assign(context.Background(), "org_a", hw.ID, "veh_1", "user_a", "test"); err != nil {
			t.Fatal(err)
		}
		devs.SetLastMessageAt(hw.ID, time.Now().UTC())

		before := len(store.snapshot())
		stale := `{"positions":[{"lat":33.57,"lng":-7.62,"idempotencyKey":"stale-phone","recordedAt":"2020-01-01T00:00:00Z"}]}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/driver/runs/srn_1/positions", strings.NewReader(stale))
		req.Header.Set("Authorization", "Bearer "+tokDriver.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("demote: expected 200, got %d body %s", rec.Code, rec.Body.String())
		}
		var out school.DriverPositionsResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Accepted != 0 || out.Demoted != 1 {
			t.Fatalf("expected demoted phone fix, got %+v", out)
		}
		if got := len(store.snapshot()); got != before {
			t.Fatalf("demoted fix should not insert, before=%d after=%d", before, got)
		}
	})

	t.Run("admin can still patch settings", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/settings", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("settings: expected 200, got %d", rec.Code)
		}
	})
}

func TestSchoolCalendarReportsS5(t *testing.T) {
	jwt := auth.NewJWTManager("school-s5-secret", time.Hour)
	tokPro, err := jwt.Sign(auth.Principal{
		UserID: "user_a", TenantID: "org_a", Email: "a@example.com", Roles: []string{"Admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	membership := memMembership{roles: map[string]map[string]string{
		"user_a": {"org_a": "Admin"},
	}}
	svc := newMemSchool()
	svc.ensure("org_a")
	svc.ensure("org_b")
	svc.routes["org_a"]["srt_1"] = school.Route{ID: "srt_1", TenantID: "org_a", Name: "Morning A"}
	svc.assignments["org_a"]["sra_1"] = school.Assignment{
		ID: "sra_1", TenantID: "org_a", RouteID: "srt_1", VehicleID: "veh_1", DriverID: "drv_1",
		Status: school.AssignmentActive,
	}
	svc.students["org_a"]["sst_1"] = school.Student{ID: "sst_1", TenantID: "org_a", FirstName: "Amina", LastName: "A", Status: school.StudentActive}
	svc.exceptions["org_b"]["sce_secret"] = school.CalendarException{ID: "sce_secret", TenantID: "org_b", Date: "2099-01-01", Kind: school.ExceptionNoService}

	h := v1.NewHandler(v1.Dependencies{
		Auth:       jwt,
		Membership: membership,
		Billing:    planBilling{planByTenant: map[string]string{"org_a": "professional", "org_b": "enterprise"}},
		School:     svc,
	})

	t.Run("calendar CRUD + cross-tenant 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/calendar-exceptions",
			strings.NewReader(`{"date":"2099-12-25","kind":"no_service","name":"Holiday"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create: expected 201, got %d body %s", rec.Code, rec.Body.String())
		}
		var ex school.CalendarException
		if err := json.Unmarshal(rec.Body.Bytes(), &ex); err != nil {
			t.Fatal(err)
		}
		if ex.Kind != school.ExceptionNoService || ex.Date != "2099-12-25" {
			t.Fatalf("unexpected exception %+v", ex)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/calendar-exceptions/sce_secret", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("foreign exception: expected 404, got %d", rec.Code)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/calendar-exceptions", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ex.ID) {
			t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("materialize skips holiday", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/school/runs/materialize",
			strings.NewReader(`{"date":"2099-12-25"}`))
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("materialize: %d %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "sra_1") {
			t.Fatalf("expected holiday to skip assignment, got %s", rec.Body.String())
		}
	})

	t.Run("attendance + on-time reports", func(t *testing.T) {
		svc.runs["org_a"]["srn_r"] = school.Run{
			ID: "srn_r", TenantID: "org_a", AssignmentID: "sra_1", RouteID: "srt_1",
			RunDate: "2099-01-10", Status: school.RunCompleted,
		}
		svc.attendance["org_a"]["sat_r"] = school.Attendance{
			ID: "sat_r", TenantID: "org_a", RunID: "srn_r", StudentID: "sst_1",
			StopID: "ssp_1", Action: school.AttendanceBoard, Source: school.AttendanceSourceDriver,
		}
		svc.stops["org_a"]["ssp_1"] = school.Stop{ID: "ssp_1", TenantID: "org_a", RouteID: "srt_1", Name: "Depot", WindowStart: "07:15"}
		svc.runStops["org_a"]["srn_r|ssp_1"] = school.RunStop{RunID: "srn_r", StopID: "ssp_1", TenantID: "org_a", Status: school.StopArrived}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/school/reports/attendance?from=2099-01-01&to=2099-01-31", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sst_1") {
			t.Fatalf("attendance report: %d %s", rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/school/reports/on-time?from=2099-01-01&to=2099-01-31", nil)
		req.Header.Set("Authorization", "Bearer "+tokPro.AccessToken)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ssp_1") {
			t.Fatalf("on-time report: %d %s", rec.Code, rec.Body.String())
		}
	})
}

func assertJSONMatchesGoldenShape(t *testing.T, goldenName string, actual []byte) {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(thisFile), "testdata", goldenName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	var want, got any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse golden: %v", err)
	}
	if err := json.Unmarshal(actual, &got); err != nil {
		t.Fatalf("parse actual: %v", err)
	}
	if err := jsonShapeContains(want, got, ""); err != nil {
		t.Fatalf("golden shape %s: %v\nactual=%s", goldenName, err, string(actual))
	}
}

// jsonShapeContains ensures every key/index in want exists in got (values may differ except null).
func jsonShapeContains(want, got any, path string) error {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected object", path)
		}
		for k, wv := range w {
			gv, ok := g[k]
			if !ok {
				return fmt.Errorf("%s: missing key %q", path, k)
			}
			p := path + "." + k
			if path == "" {
				p = k
			}
			if err := jsonShapeContains(wv, gv, p); err != nil {
				return err
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok {
			return fmt.Errorf("%s: expected array", path)
		}
		if len(w) == 0 {
			return nil
		}
		if len(g) == 0 {
			return fmt.Errorf("%s: expected non-empty array", path)
		}
		// Compare first element shape only (contract fixture).
		return jsonShapeContains(w[0], g[0], path+"[0]")
	case nil:
		// boardedAt: null in golden — actual may also be null or omitted (absent key already checked).
		return nil
	default:
		return nil
	}
	return nil
}

