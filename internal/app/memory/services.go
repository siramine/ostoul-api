package memory

import (
	"context"
	"sync"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/fleets"
	"github.com/ostoul/ostoul-api/internal/platform/validate"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// FleetService is an in-memory fleets.Service for scaffolding.
type FleetService struct {
	mu   sync.RWMutex
	byID map[string]fleets.Fleet
}

func NewFleetService() *FleetService {
	return &FleetService{byID: map[string]fleets.Fleet{}}
}

func (s *FleetService) Create(_ context.Context, tenantID string, in fleets.CreateInput) (fleets.Fleet, error) {
	if err := validate.RequireNonEmpty("name", in.Name); err != nil {
		return fleets.Fleet{}, err
	}
	f := fleets.Fleet{
		ID:       ids.New("flt"),
		TenantID: tenantID,
		Name:     in.Name,
		Region:   in.Region,
	}
	s.mu.Lock()
	s.byID[f.ID] = f
	s.mu.Unlock()
	return f, nil
}

func (s *FleetService) Get(_ context.Context, tenantID, id string) (fleets.Fleet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	f, ok := s.byID[id]
	if !ok || f.TenantID != tenantID || f.DeletedAt != nil {
		return fleets.Fleet{}, apperr.NotFound("fleet")
	}
	return f, nil
}

func (s *FleetService) List(_ context.Context, tenantID string) ([]fleets.Fleet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]fleets.Fleet, 0)
	for _, f := range s.byID {
		if f.TenantID == tenantID && f.DeletedAt == nil {
			out = append(out, f)
		}
	}
	return out, nil
}

func (s *FleetService) Delete(_ context.Context, tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.byID[id]
	if !ok || f.TenantID != tenantID || f.DeletedAt != nil {
		return apperr.NotFound("fleet")
	}
	now := time.Now().UTC()
	f.DeletedAt = &now
	s.byID[id] = f
	return nil
}

func (s *FleetService) Restore(_ context.Context, tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.byID[id]
	if !ok || f.TenantID != tenantID || f.DeletedAt == nil {
		return apperr.NotFound("fleet")
	}
	f.DeletedAt = nil
	s.byID[id] = f
	return nil
}

// VehicleService is an in-memory vehicles.Service.
type VehicleService struct {
	mu   sync.RWMutex
	byID map[string]vehicles.Vehicle
}

func NewVehicleService() *VehicleService {
	return &VehicleService{byID: map[string]vehicles.Vehicle{}}
}

func (s *VehicleService) Create(_ context.Context, tenantID string, in vehicles.CreateInput) (vehicles.Vehicle, error) {
	if err := validate.RequireNonEmpty("plate", in.Plate); err != nil {
		return vehicles.Vehicle{}, err
	}
	v := vehicles.Vehicle{
		ID:        ids.New("veh"),
		TenantID:  tenantID,
		FleetID:   in.FleetID,
		BranchID:  in.BranchID,
		Plate:     in.Plate,
		Model:     in.Model,
		VIN:       in.VIN,
		ClassID:   in.ClassID,
		GroupID:   in.GroupID,
		DeviceID:  in.DeviceID,
		FuelType:  in.FuelType,
		Year:      in.Year,
		Color:     in.Color,
		Notes:     in.Notes,
		Status:    vehicles.StatusOffline,
		UpdatedAt: time.Now().UTC(),
	}
	s.mu.Lock()
	s.byID[v.ID] = v
	s.mu.Unlock()
	return v, nil
}

func (s *VehicleService) Get(_ context.Context, tenantID, id string) (vehicles.Vehicle, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.byID[id]
	if !ok || v.TenantID != tenantID || v.DeletedAt != nil {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	return v, nil
}

func (s *VehicleService) List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[vehicles.Vehicle], error) {
	return s.ListFiltered(ctx, tenantID, p, vehicles.ListFilter{})
}

func (s *VehicleService) ListFiltered(_ context.Context, tenantID string, p paging.Params, f vehicles.ListFilter) (paging.Result[vehicles.Vehicle], error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]vehicles.Vehicle, 0)
	for _, v := range s.byID {
		if v.TenantID != tenantID {
			continue
		}
		if !f.IncludeDeleted && v.DeletedAt != nil {
			continue
		}
		if f.BranchID != "" && v.BranchID != f.BranchID {
			continue
		}
		if f.BranchIDs != nil {
			ids := *f.BranchIDs
			ok := v.BranchID == ""
			for _, id := range ids {
				if v.BranchID == id {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		items = append(items, v)
	}
	return paging.NewResult(items, len(items), p), nil
}

func (s *VehicleService) SoftDelete(_ context.Context, tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.byID[id]
	if !ok || v.TenantID != tenantID || v.DeletedAt != nil {
		return apperr.NotFound("vehicle")
	}
	now := time.Now().UTC()
	v.DeletedAt = &now
	s.byID[id] = v
	return nil
}

func (s *VehicleService) Restore(_ context.Context, tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.byID[id]
	if !ok || v.TenantID != tenantID || v.DeletedAt == nil {
		return apperr.NotFound("vehicle")
	}
	v.DeletedAt = nil
	s.byID[id] = v
	return nil
}

func (s *VehicleService) Update(ctx context.Context, tenantID, id string, in vehicles.UpdateInput) (vehicles.Vehicle, error) {
	v, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if in.FleetID != "" {
		v.FleetID = in.FleetID
	}
	if in.BranchID != nil {
		v.BranchID = *in.BranchID
	}
	if in.Plate != "" {
		v.Plate = in.Plate
	}
	if in.Model != "" {
		v.Model = in.Model
	}
	if in.VIN != "" {
		v.VIN = in.VIN
	}
	if in.ClassID != "" {
		v.ClassID = in.ClassID
	}
	if in.GroupID != "" {
		v.GroupID = in.GroupID
	}
	if in.Status != "" {
		v.Status = in.Status
	}
	if in.DeviceID != "" {
		v.DeviceID = in.DeviceID
	}
	if in.FuelType != "" {
		v.FuelType = in.FuelType
	}
	if in.Year != nil {
		v.Year = *in.Year
	}
	if in.Color != "" {
		v.Color = in.Color
	}
	if in.Notes != "" {
		v.Notes = in.Notes
	}
	v.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	s.byID[id] = v
	s.mu.Unlock()
	return v, nil
}

func (s *VehicleService) SetPhotoKey(ctx context.Context, tenantID, id, photoKey string) (vehicles.Vehicle, error) {
	v, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	v.PhotoKey = photoKey
	if photoKey != "" {
		v.PhotoURL = "/api/v1/files/vehicle/" + id + "/photo"
	} else {
		v.PhotoURL = ""
	}
	v.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	s.byID[id] = v
	s.mu.Unlock()
	return v, nil
}

func (s *VehicleService) AssignDriver(ctx context.Context, tenantID, vehicleID, driverID string) (vehicles.Vehicle, error) {
	v, err := s.Get(ctx, tenantID, vehicleID)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	v.DriverID = driverID
	v.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	s.byID[vehicleID] = v
	s.mu.Unlock()
	return v, nil
}

// DeviceService is an in-memory devices.Service.
type DeviceService struct {
	mu          sync.RWMutex
	byID        map[string]devices.Device
	assignments map[string][]devices.Assignment
	Commands    devices.CommandPort
	Mapper      devices.Mapper
}

func NewDeviceService() *DeviceService {
	return &DeviceService{
		byID:        map[string]devices.Device{},
		assignments: map[string][]devices.Assignment{},
	}
}

func (s *DeviceService) Provision(ctx context.Context, tenantID, imei, serial, model string) (devices.Device, error) {
	if err := validate.RequireNonEmpty("imei", imei); err != nil {
		return devices.Device{}, err
	}
	d := devices.Device{
		ID:       ids.New("dev"),
		TenantID: tenantID,
		IMEI:     imei,
		Serial:   serial,
		Model:    model,
		Kind:     devices.KindHardware,
		State:    devices.StateUnassigned,
	}
	s.mu.Lock()
	s.byID[d.ID] = d
	s.mu.Unlock()
	if s.Commands == nil {
		return d, nil
	}
	if err := s.linkTraccar(ctx, &d); err != nil {
		d.State = devices.StateFailed
		s.mu.Lock()
		s.byID[d.ID] = d
		s.mu.Unlock()
		return d, err
	}
	d.Mapped = true
	s.mu.Lock()
	s.byID[d.ID] = d
	s.mu.Unlock()
	return d, nil
}

func (s *DeviceService) EnsureMapping(ctx context.Context, tenantID, id string) (devices.Device, error) {
	d, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	if s.Commands == nil {
		return d, nil
	}
	if err := s.linkTraccar(ctx, &d); err != nil {
		d.State = devices.StateFailed
		s.mu.Lock()
		s.byID[d.ID] = d
		s.mu.Unlock()
		return d, err
	}
	d.Mapped = true
	if d.State == devices.StateFailed {
		d.State = devices.StateUnassigned
	}
	s.mu.Lock()
	s.byID[d.ID] = d
	s.mu.Unlock()
	return d, nil
}

func (s *DeviceService) EnsureMobileDriver(_ context.Context, tenantID, vehicleID string) (devices.Device, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return devices.Device{}, apperr.Validation("vehicleId required")
	}
	imei := "MOBILE-" + vehicleID
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.byID {
		if d.TenantID == tenantID && d.IMEI == imei && d.DeletedAt == nil {
			d.VehicleID = vehicleID
			d.Kind = devices.KindMobileDriver
			s.byID[d.ID] = d
			return d, nil
		}
	}
	d := devices.Device{
		ID:        ids.New("dev"),
		TenantID:  tenantID,
		IMEI:      imei,
		Serial:    imei,
		Model:     "mobile_driver",
		Kind:      devices.KindMobileDriver,
		VehicleID: vehicleID,
		State:     devices.StateOffline,
	}
	s.byID[d.ID] = d
	return d, nil
}

// SetLastMessageAt is a test helper for hybrid tracker-freshness.
func (s *DeviceService) SetLastMessageAt(id string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok {
		return
	}
	d.LastMessageAt = at
	s.byID[id] = d
}

func (s *DeviceService) FreshestHardwareLastMessage(_ context.Context, tenantID, vehicleID string) (time.Time, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return time.Time{}, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var best time.Time
	for _, d := range s.byID {
		if d.TenantID != tenantID || d.VehicleID != vehicleID || d.DeletedAt != nil {
			continue
		}
		kind := d.Kind
		if kind == "" {
			kind = devices.KindHardware
		}
		if kind != devices.KindHardware || d.LastMessageAt.IsZero() {
			continue
		}
		if d.LastMessageAt.After(best) {
			best = d.LastMessageAt
		}
	}
	return best, nil
}

func (s *DeviceService) linkTraccar(ctx context.Context, d *devices.Device) error {
	uniqueID := d.IMEI
	if uniqueID == "" {
		uniqueID = d.Serial
	}
	traccarID, err := s.Commands.EnsureDevice(ctx, uniqueID, d.Serial)
	if err != nil {
		return err
	}
	if s.Mapper == nil {
		d.TraccarDeviceID = traccarID
		return nil
	}
	return s.Mapper.Upsert(ctx, devices.Mapping{
		OstoulDeviceID:  d.ID,
		TraccarDeviceID: traccarID,
		TenantID:        d.TenantID,
		VehicleID:       d.VehicleID,
	})
}

func (s *DeviceService) Get(_ context.Context, tenantID, id string) (devices.Device, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID || d.DeletedAt != nil {
		return devices.Device{}, apperr.NotFound("device")
	}
	return d, nil
}

func (s *DeviceService) GetByIMEI(_ context.Context, tenantID, imei string) (devices.Device, error) {
	imei = strings.TrimSpace(imei)
	if imei == "" {
		return devices.Device{}, apperr.Validation("imei required", apperr.FieldIssue{Field: "imei", Issue: "required"})
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.byID {
		if d.TenantID == tenantID && d.DeletedAt == nil && d.IMEI == imei {
			return d, nil
		}
	}
	return devices.Device{}, apperr.NotFound("device")
}

func (s *DeviceService) List(_ context.Context, tenantID string) ([]devices.Device, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]devices.Device, 0)
	for _, d := range s.byID {
		if d.TenantID == tenantID && d.DeletedAt == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *DeviceService) SoftDelete(_ context.Context, tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID || d.DeletedAt != nil {
		return apperr.NotFound("device")
	}
	now := time.Now().UTC()
	d.DeletedAt = &now
	s.byID[id] = d
	return nil
}

func (s *DeviceService) Restore(_ context.Context, tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID || d.DeletedAt == nil {
		return apperr.NotFound("device")
	}
	d.DeletedAt = nil
	s.byID[id] = d
	return nil
}

// Configure pushes config via CommandPort when wired; otherwise returns unavailable.
func (s *DeviceService) Configure(ctx context.Context, tenantID, id string, config map[string]any) (devices.Device, error) {
	d, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	if s.Commands == nil {
		return devices.Device{}, apperr.Unavailable("traccar api token not configured")
	}
	if _, err := s.Commands.Send(ctx, id, "custom", config); err != nil {
		return devices.Device{}, err
	}
	return d, nil
}

// Reboot sends a reboot via CommandPort when wired; otherwise returns unavailable.
func (s *DeviceService) Reboot(ctx context.Context, tenantID, id string) (devices.Device, error) {
	d, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	if s.Commands == nil {
		return devices.Device{}, apperr.Unavailable("traccar api token not configured")
	}
	if _, err := s.Commands.Send(ctx, id, "deviceReboot", nil); err != nil {
		return devices.Device{}, err
	}
	return d, nil
}

func (s *DeviceService) Assign(_ context.Context, tenantID, id, vehicleID, actorID, reason string) (devices.Device, error) {
	if vehicleID == "" {
		return devices.Device{}, apperr.Validation("vehicleId required")
	}
	d, err := s.Get(context.Background(), tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.assignments[id] {
		if s.assignments[id][i].UnassignedAt == nil {
			t := now
			s.assignments[id][i].UnassignedAt = &t
			if actorID != "" {
				s.assignments[id][i].ActorID = actorID
			}
			if reason != "" {
				s.assignments[id][i].Reason = reason
			}
		}
	}
	d.VehicleID = vehicleID
	if d.State == devices.StateUnassigned || d.State == devices.StateFailed {
		d.State = devices.StateOffline
	}
	s.byID[id] = d
	s.assignments[id] = append(s.assignments[id], devices.Assignment{
		ID:         ids.New("asg"),
		TenantID:   tenantID,
		DeviceID:   id,
		VehicleID:  vehicleID,
		AssignedAt: now,
		ActorID:    actorID,
		Reason:     reason,
	})
	return d, nil
}

func (s *DeviceService) Unassign(_ context.Context, tenantID, id, actorID, reason string) (devices.Device, error) {
	d, err := s.Get(context.Background(), tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.assignments[id] {
		if s.assignments[id][i].UnassignedAt == nil {
			t := now
			s.assignments[id][i].UnassignedAt = &t
			if actorID != "" {
				s.assignments[id][i].ActorID = actorID
			}
			if reason != "" {
				s.assignments[id][i].Reason = reason
			}
		}
	}
	d.VehicleID = ""
	d.State = devices.StateUnassigned
	s.byID[id] = d
	return d, nil
}

func (s *DeviceService) ListAssignments(_ context.Context, tenantID, id string) ([]devices.Assignment, error) {
	if _, err := s.Get(context.Background(), tenantID, id); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]devices.Assignment(nil), s.assignments[id]...)
	return out, nil
}

// AlertService is an in-memory alerts.Service.
type AlertService struct {
	mu   sync.RWMutex
	byID map[string]alerts.Alert
}

func NewAlertService() *AlertService {
	return &AlertService{byID: map[string]alerts.Alert{}}
}

func (s *AlertService) Seed(a alerts.Alert) {
	s.mu.Lock()
	s.byID[a.ID] = a
	s.mu.Unlock()
}

func (s *AlertService) List(_ context.Context, tenantID string, p paging.Params, status alerts.Status) (paging.Result[alerts.Alert], error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]alerts.Alert, 0)
	for _, a := range s.byID {
		if a.TenantID != tenantID {
			continue
		}
		if status != "" && a.Status != status {
			continue
		}
		items = append(items, a)
	}
	return paging.NewResult(items, len(items), p), nil
}

func (s *AlertService) Get(_ context.Context, tenantID, id string) (alerts.Alert, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.byID[id]
	if !ok || a.TenantID != tenantID {
		return alerts.Alert{}, apperr.NotFound("alert")
	}
	return a, nil
}

func (s *AlertService) Acknowledge(ctx context.Context, tenantID, id, actorID string) (alerts.Alert, error) {
	a, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	now := time.Now().UTC()
	a.Status = alerts.StatusAcknowledged
	a.AssignedTo = actorID
	a.AcknowledgedAt = &now
	a.AcknowledgedBy = actorID
	a.Time = a.CreatedAt
	s.mu.Lock()
	s.byID[id] = a
	s.mu.Unlock()
	return a, nil
}

func (s *AlertService) Resolve(ctx context.Context, tenantID, id, actorID string) (alerts.Alert, error) {
	a, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	now := time.Now().UTC()
	a.Status = alerts.StatusResolved
	if a.AssignedTo == "" {
		a.AssignedTo = actorID
	}
	if a.AcknowledgedAt == nil {
		a.AcknowledgedAt = &now
		a.AcknowledgedBy = actorID
	}
	a.ResolvedAt = &now
	a.ResolvedBy = actorID
	a.Time = a.CreatedAt
	s.mu.Lock()
	s.byID[id] = a
	s.mu.Unlock()
	return a, nil
}

func (s *AlertService) Assign(ctx context.Context, tenantID, id, assignee string) (alerts.Alert, error) {
	a, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	a.AssignedTo = assignee
	s.mu.Lock()
	s.byID[id] = a
	s.mu.Unlock()
	return a, nil
}

func (s *AlertService) SetNotes(ctx context.Context, tenantID, id, notes string) (alerts.Alert, error) {
	a, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	a.Notes = notes
	s.mu.Lock()
	s.byID[id] = a
	s.mu.Unlock()
	return a, nil
}
