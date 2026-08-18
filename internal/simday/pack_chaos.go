package simday

import (
	"context"
	"fmt"
	"time"

	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

func (d *Day) packChaos(ctx context.Context) error {
	disp := d.Actors.Dispatcher

	// 1) Assign blocked by OOS DVIR on dedicated maintenance vehicle.
	var job struct {
		ID string `json:"id"`
	}
	status, err := disp.LogJSON(ctx, "chaosCreateJob", "POST", "/api/v1/jobs", map[string]any{
		"reference":    "SIM-CHAOS-DVIR",
		"customerName": "Blocked assign demo",
		"priority":     "Low",
		"stops": []map[string]any{
			{"kind": "service", "address": "Casa DC", "lat": PlaceCasaDC[0], "lng": PlaceCasaDC[1]},
		},
	}, &job)
	if err != nil || status >= 300 {
		return fmt.Errorf("chaos create: status=%d err=%v", status, err)
	}
	status, _ = disp.LogJSON(ctx, "chaosAssignBlocked", "POST", "/api/v1/jobs/"+job.ID+"/assign", map[string]string{
		"vehicleId": simfixture.VehChaosOOS,
		"driverId":  "seed_drv_5",
	}, nil)
	if status != 409 {
		d.Log.Warn("expected assign 409 for OOS DVIR", "status", status)
	} else {
		d.Log.Info("chaos: assign correctly blocked by DVIR", "status", 409)
	}

	// 2) Field-service short SLA job → breach, then late complete → rescue.
	var fsOut struct {
		Job struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	slaDue := time.Now().UTC().Add(45 * time.Second).Format(time.RFC3339)
	status, err = disp.LogJSON(ctx, "chaosFSJob", "POST", "/api/v1/field-service/jobs", map[string]any{
		"presetId":    "seed_fsp_sla",
		"reference":   "SIM-CHAOS-SLA",
		"customerRef": "SLA-DEMO",
		"slaDueAt":    slaDue,
		"vehicleId":   simfixture.VehFieldService,
		"driverId":    "seed_drv_7",
	}, &fsOut)
	if err != nil {
		d.Log.Warn("fs job create transport error", "err", err)
	}
	fsID := fsOut.Job.ID
	if fsID != "" && status < 300 {
		_, _ = disp.LogJSON(ctx, "chaosFSAssign", "POST", "/api/v1/jobs/"+fsID+"/assign", map[string]string{
			"vehicleId": simfixture.VehFieldService,
			"driverId":  "seed_drv_7",
		}, nil)
		_, _ = disp.LogJSON(ctx, "chaosFSStart", "POST", "/api/v1/jobs/"+fsID+"/status", map[string]string{
			"status": "in_progress",
		}, nil)
		d.Tel.SetMission(simfixture.VehFieldService, &telemetry.Mission{
			Waypoints: []telemetry.LatLng{
				{Lat: PlaceRabat[0], Lng: PlaceRabat[1]},
			},
			DwellSec: 60,
		})
		d.Log.Info("chaos: waiting for SLA breach window", "slaDueAt", slaDue)
		_ = Sleep(ctx, 75*time.Second)
		_, _ = disp.LogJSON(ctx, "chaosSLAReport", "GET",
			"/api/v1/field-service/reports/sla?from="+time.Now().UTC().Add(-24*time.Hour).Format(time.RFC3339)+
				"&to="+time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339), nil, nil)
		_, _ = disp.LogJSON(ctx, "chaosFSCompleteLate", "POST", "/api/v1/jobs/"+fsID+"/status", map[string]string{
			"status": "completed",
		}, nil)
	}

	// 3) Offline gap on rental vehicle (Marrakech — far from other verticals).
	d.Tel.SetMission(simfixture.VehRental, &telemetry.Mission{ForceOffline: true})
	d.Log.Info("chaos: rental vehicle forced offline for gap demo", "vehicle", simfixture.VehRental)
	_ = Sleep(ctx, 30*time.Second)

	_, _ = disp.LogJSON(ctx, "exceptions", "GET", "/api/v1/ops/exceptions", nil, nil)
	return nil
}
