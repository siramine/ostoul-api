package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func (h *Handler) postSchoolDriverPositions(w http.ResponseWriter, r *http.Request) {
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
	if h.deps.Devices == nil {
		httpx.WriteError(w, apperr.Unavailable("devices service not configured"))
		return
	}
	if h.deps.Pipeline == nil {
		httpx.WriteError(w, apperr.Unavailable("ingestion pipeline not configured"))
		return
	}

	var in school.DriverPositionsInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(in.Positions) == 0 {
		httpx.WriteError(w, apperr.Validation("positions required"))
		return
	}
	if len(in.Positions) > 100 {
		httpx.WriteError(w, apperr.Validation("at most 100 positions per request"))
		return
	}

	run, err := svc.GetRun(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := assertSchoolDriverRunAccess(run, h.schoolActorDriverID(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	driverID := h.schoolActorDriverID(r)
	if h.deps.SchoolPosLimiter != nil {
		key := tid + ":" + driverID + ":" + run.ID
		if !h.deps.SchoolPosLimiter.Allow(key) {
			writeRateLimited(w)
			return
		}
	}
	if strings.TrimSpace(run.VehicleID) == "" {
		httpx.WriteError(w, apperr.Validation("run has no vehicle assigned"))
		return
	}

	settings, err := svc.GetSettings(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	vehicleOverride := ""
	if h.deps.Vehicles != nil {
		if v, verr := h.deps.Vehicles.Get(r.Context(), tid, run.VehicleID); verr == nil {
			vehicleOverride = v.SchoolPositionSource
		}
	}
	posSrc := school.EffectivePositionSource(settings.PositionSource, vehicleOverride)
	if !school.PhoneTrackingAllowed(posSrc) {
		httpx.WriteError(w, apperr.Conflict("phone positions disabled; position_source=tracker"))
		return
	}

	dev, err := h.deps.Devices.EnsureMobileDriver(r.Context(), tid, run.VehicleID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	now := time.Now().UTC()
	var trackerLast time.Time
	hybrid := school.NormalizePositionSource(posSrc) == school.PositionSourceHybrid
	if hybrid {
		trackerLast, err = h.deps.Devices.FreshestHardwareLastMessage(r.Context(), tid, run.VehicleID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
	}

	prepared := make([]telemetry.Position, 0, len(in.Positions))
	demoted := 0
	for _, raw := range in.Positions {
		key := strings.TrimSpace(raw.IdempotencyKey)
		if key == "" {
			httpx.WriteError(w, apperr.Validation("idempotencyKey required on each position"))
			return
		}
		if raw.Lat < -90 || raw.Lat > 90 || raw.Lng < -180 || raw.Lng > 180 {
			httpx.WriteError(w, apperr.Validation("invalid lat/lng"))
			return
		}
		recordedAt := now
		if raw.RecordedAt != nil && !raw.RecordedAt.IsZero() {
			recordedAt = raw.RecordedAt.UTC()
		}
		if hybrid && school.ShouldDemotePhoneFix(trackerLast, recordedAt, now) {
			demoted++
			continue
		}

		attrs := map[string]any{
			"source": school.AttrSourceMobileDriver,
			"runId":  run.ID,
		}
		if raw.AccuracyM != nil {
			attrs["gps_accuracy_m"] = *raw.AccuracyM
		}
		pos := telemetry.Position{
			ID:         school.PositionIDFromIdempotencyKey(tid, key),
			TenantID:   tid,
			DeviceID:   dev.ID,
			VehicleID:  run.VehicleID,
			Lat:        raw.Lat,
			Lng:        raw.Lng,
			RecordedAt: recordedAt,
			ReceivedAt: now,
			Attributes: attrs,
		}
		if raw.SpeedKmh != nil {
			pos.SpeedKmh = *raw.SpeedKmh
		}
		if raw.Heading != nil {
			pos.Heading = *raw.Heading
		}
		if raw.AltitudeM != nil {
			pos.AltitudeM = *raw.AltitudeM
		}
		if pos.ID == "" {
			pos.ID = ids.New("pos")
		}
		prepared = append(prepared, pos)
	}

	if len(prepared) > 0 {
		if err := h.deps.Pipeline.HandlePositions(r.Context(), prepared); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}

	h.recordAudit(r, tid, "school.driver.positions", run.ID)
	httpx.WriteJSON(w, http.StatusOK, school.DriverPositionsResult{
		Accepted:  len(prepared),
		Demoted:   demoted,
		DeviceID:  dev.ID,
		VehicleID: run.VehicleID,
	})
}
