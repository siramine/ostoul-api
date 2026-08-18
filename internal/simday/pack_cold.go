package simday

import (
	"context"
	"fmt"
	"time"

	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

func (d *Day) packCold(ctx context.Context) error {
	disp := d.Actors.Dispatcher
	drv := d.Actors.Driver2

	type job struct {
		ID    string `json:"id"`
		Stops []struct {
			ID   string  `json:"id"`
			Kind string  `json:"kind"`
			Lat  float64 `json:"lat"`
			Lng  float64 `json:"lng"`
		} `json:"stops"`
	}

	var created job
	status, err := disp.LogJSON(ctx, "createColdJob", "POST", "/api/v1/jobs", map[string]any{
		"reference":    "SIM-CC-001",
		"customerName": "Marjane Cold Chain",
		"priority":     "High",
		"notes":        "simday cold-chain excursion",
		"branchId":     "seed_br_casa",
		"stops": []map[string]any{
			{"kind": "pickup", "address": "Kenitra cold depot", "lat": PlaceKenitra[0], "lng": PlaceKenitra[1]},
			{"kind": "pickup", "address": "Rabat Agdal cross-dock", "lat": PlaceRabat[0], "lng": PlaceRabat[1]},
			{"kind": "delivery", "address": "Californie cold aisle", "lat": PlaceCalifornie[0], "lng": PlaceCalifornie[1]},
		},
	}, &created)
	if err != nil || status >= 300 {
		return fmt.Errorf("create cold job: status=%d err=%v", status, err)
	}

	_, _ = disp.LogJSON(ctx, "attachProfile", "POST", "/api/v1/jobs/"+created.ID+"/cold-chain-profile", map[string]any{
		"profileId": "seed_csp_chilled",
	}, nil)

	_, _ = disp.LogJSON(ctx, "assignCold", "POST", "/api/v1/jobs/"+created.ID+"/assign", map[string]string{
		"vehicleId": simfixture.VehColdChilled,
		"driverId":  "seed_drv_2",
	}, &created)
	_, _ = disp.LogJSON(ctx, "startCold", "POST", "/api/v1/jobs/"+created.ID+"/status", map[string]string{
		"status": "in_progress",
	}, &created)

	wps := []telemetry.LatLng{
		{Lat: PlaceKenitra[0], Lng: PlaceKenitra[1]},
		{Lat: PlaceRabat[0], Lng: PlaceRabat[1]},
		{Lat: PlaceCalifornie[0], Lng: PlaceCalifornie[1]},
	}
	d.Tel.SetMission(simfixture.VehColdChilled, &telemetry.Mission{Waypoints: wps, DwellSec: 30, Excursion: true})

	_ = Sleep(ctx, 90*time.Second)
	_, _ = disp.LogJSON(ctx, "coldLive", "GET", "/api/v1/cold-chain/live?vehicleId="+simfixture.VehColdChilled, nil, nil)
	_, _ = disp.LogJSON(ctx, "alerts", "GET", "/api/v1/alerts?limit=20", nil, nil)

	if len(created.Stops) >= 2 {
		_, _ = drv.LogJSON(ctx, "arrivePickup", "POST",
			fmt.Sprintf("/api/v1/jobs/%s/stops/%s/arrive", created.ID, created.Stops[0].ID), nil, nil)
		_, _ = drv.LogJSON(ctx, "completePickup", "POST",
			fmt.Sprintf("/api/v1/jobs/%s/stops/%s/complete", created.ID, created.Stops[0].ID), nil, nil)
		_ = Sleep(ctx, 60*time.Second)
		st := created.Stops[1]
		_, _ = drv.LogJSON(ctx, "arriveDelivery", "POST",
			fmt.Sprintf("/api/v1/jobs/%s/stops/%s/arrive", created.ID, st.ID), nil, nil)
		_, _ = drv.MultipartPOD(ctx, created.ID, st.ID, "Cold Receiver", st.Lat, st.Lng)
	}
	_, _ = drv.LogJSON(ctx, "completeColdJob", "POST", "/api/v1/jobs/"+created.ID+"/status", map[string]string{
		"status": "completed",
	}, nil)
	d.Tel.ClearMission(simfixture.VehColdChilled)
	return nil
}
