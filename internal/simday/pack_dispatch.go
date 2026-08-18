package simday

import (
	"context"
	"fmt"
	"time"

	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

func (d *Day) packDispatch(ctx context.Context) error {
	disp := d.Actors.Dispatcher
	drv := d.Actors.Driver1

	type stop struct {
		Kind    string  `json:"kind"`
		Address string  `json:"address"`
		Lat     float64 `json:"lat"`
		Lng     float64 `json:"lng"`
	}
	type job struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Stops  []struct {
			ID     string  `json:"id"`
			Kind   string  `json:"kind"`
			Status string  `json:"status"`
			Lat    float64 `json:"lat"`
			Lng    float64 `json:"lng"`
		} `json:"stops"`
	}

	var created job
	status, err := disp.LogJSON(ctx, "createJob", "POST", "/api/v1/jobs", map[string]any{
		"reference":    "SIM-DISP-001",
		"customerName": "Carrefour Californie",
		"priority":     "Medium",
		"notes":        "simday dispatch pack",
		"branchId":     "seed_br_casa",
		"stops": []stop{
			{Kind: "pickup", Address: "Casablanca DC", Lat: PlaceCasaDC[0], Lng: PlaceCasaDC[1]},
			{Kind: "delivery", Address: "Californie", Lat: PlaceCalifornie[0], Lng: PlaceCalifornie[1]},
		},
	}, &created)
	if err != nil || status >= 300 {
		return fmt.Errorf("create job: status=%d err=%v", status, err)
	}

	status, err = disp.LogJSON(ctx, "assignJob", "POST", "/api/v1/jobs/"+created.ID+"/assign", map[string]string{
		"vehicleId": simfixture.VehDispatch,
		"driverId":  "seed_drv_1",
	}, &created)
	if err != nil || status >= 300 {
		return fmt.Errorf("assign: status=%d err=%v", status, err)
	}

	status, err = disp.LogJSON(ctx, "startJob", "POST", "/api/v1/jobs/"+created.ID+"/status", map[string]string{
		"status": "in_progress",
	}, &created)
	if err != nil || status >= 300 {
		return fmt.Errorf("start: status=%d err=%v", status, err)
	}

	_, _ = disp.LogJSON(ctx, "trackingLink", "POST", "/api/v1/jobs/"+created.ID+"/tracking-links", map[string]any{
		"label": "Customer ETA",
	}, nil)

	waypoints := make([]telemetry.LatLng, 0, len(created.Stops))
	for _, st := range created.Stops {
		waypoints = append(waypoints, telemetry.LatLng{Lat: st.Lat, Lng: st.Lng})
	}
	d.Tel.SetMission(simfixture.VehDispatch, &telemetry.Mission{Waypoints: waypoints, DwellSec: 25})

	// Wait for vehicle to approach first stop, then driver arrive/complete.
	if err := Sleep(ctx, 45*time.Second); err != nil {
		return err
	}
	if len(created.Stops) == 0 {
		_ = disp.MustJSON(ctx, "GET", "/api/v1/jobs/"+created.ID, nil, &created)
	}
	for i, st := range created.Stops {
		_, _ = drv.LogJSON(ctx, "arrive", "POST",
			fmt.Sprintf("/api/v1/jobs/%s/stops/%s/arrive", created.ID, st.ID), map[string]any{}, nil)
		if st.Kind == "delivery" {
			_, _ = drv.MultipartPOD(ctx, created.ID, st.ID, "Simday Receiver", st.Lat, st.Lng)
		} else {
			_, _ = drv.LogJSON(ctx, "completeStop", "POST",
				fmt.Sprintf("/api/v1/jobs/%s/stops/%s/complete", created.ID, st.ID), map[string]any{}, nil)
		}
		if i < len(created.Stops)-1 {
			_ = Sleep(ctx, 40*time.Second)
		}
	}

	_, _ = drv.LogJSON(ctx, "completeJob", "POST", "/api/v1/jobs/"+created.ID+"/status", map[string]string{
		"status": "completed",
	}, nil)
	d.Tel.ClearMission(simfixture.VehDispatch)
	return nil
}
