package simday

import (
	"context"
	"fmt"
	"time"

	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

func (d *Day) packWaste(ctx context.Context) error {
	disp := d.Actors.Dispatcher
	drv := d.Actors.Driver1
	today := time.Now().UTC().Format("2006-01-02")

	var gen struct {
		Items []struct {
			ID        string `json:"id"`
			RouteID   string `json:"routeId"`
			Status    string `json:"status"`
			VehicleID string `json:"vehicleId"`
		} `json:"items"`
	}
	status, err := disp.LogJSON(ctx, "wasteGenerate", "POST", "/api/v1/waste/runs/generate", map[string]any{
		"date":     today,
		"routeIds": []string{"seed_wrt_1", "seed_wrt_2"},
	}, &gen)
	if err != nil || status >= 300 {
		return fmt.Errorf("waste generate: status=%d err=%v", status, err)
	}

	var list struct {
		Items []struct {
			ID      string `json:"id"`
			RouteID string `json:"routeId"`
			Status  string `json:"status"`
		} `json:"items"`
	}
	_, _ = disp.LogJSON(ctx, "wasteListRuns", "GET", "/api/v1/waste/runs?date="+today, nil, &list)
	if len(list.Items) == 0 && len(gen.Items) == 0 {
		return fmt.Errorf("no waste runs generated")
	}
	runs := list.Items
	if len(runs) == 0 {
		for _, g := range gen.Items {
			runs = append(runs, struct {
				ID      string `json:"id"`
				RouteID string `json:"routeId"`
				Status  string `json:"status"`
			}{ID: g.ID, RouteID: g.RouteID, Status: g.Status})
		}
	}

	var runA, runB string
	for _, r := range runs {
		if r.RouteID == "seed_wrt_1" {
			runA = r.ID
		}
		if r.RouteID == "seed_wrt_2" {
			runB = r.ID
		}
	}
	if runA == "" && len(runs) > 0 {
		runA = runs[0].ID
	}
	if runB == "" && len(runs) > 1 {
		runB = runs[1].ID
	}

	if runA != "" {
		_, _ = disp.LogJSON(ctx, "wasteAssignA", "PATCH", "/api/v1/waste/runs/"+runA, map[string]any{
			"vehicleId": simfixture.VehWasteA,
			"driverId":  "seed_drv_1",
		}, nil)
		_, _ = disp.LogJSON(ctx, "wasteStartA", "POST", "/api/v1/waste/runs/"+runA+"/start", map[string]any{}, nil)

		d.Tel.SetMission(simfixture.VehWasteA, &telemetry.Mission{
			Waypoints: []telemetry.LatLng{
				{Lat: PlaceCasaDC[0] + 0.008, Lng: PlaceCasaDC[1] - 0.006},
				{Lat: PlaceCasaCentre[0] - 0.01, Lng: PlaceCasaCentre[1] - 0.01},
				{Lat: PlaceAnfa[0], Lng: PlaceAnfa[1]},
			},
			DwellSec: 50, // ≥45s for dwell verify
		})

		_ = Sleep(ctx, 55*time.Second)
		// Driver confirm first stop; leave dwell for others.
		var progress struct {
			Stops []struct {
				StopID string `json:"stopId"`
				ID     string `json:"id"`
				Status string `json:"status"`
				Name   string `json:"name"`
			} `json:"stops"`
		}
		_, _ = disp.LogJSON(ctx, "wasteProgress", "GET", "/api/v1/waste/runs/"+runA+"/progress", nil, &progress)
		if len(progress.Stops) > 0 {
			sid := progress.Stops[0].StopID
			if sid == "" {
				sid = progress.Stops[0].ID
			}
			_, _ = drv.LogJSON(ctx, "wasteService", "POST",
				fmt.Sprintf("/api/v1/waste/runs/%s/stops/%s/service", runA, sid),
				map[string]any{"method": "driver_confirm"}, nil)
		}
		_ = Sleep(ctx, 2*time.Minute)
		_, _ = disp.LogJSON(ctx, "wasteCompleteA", "POST", "/api/v1/waste/runs/"+runA+"/complete", map[string]any{}, nil)
		d.Tel.ClearMission(simfixture.VehWasteA)
	}

	// Route B: start, skip one, complete early → misses.
	if runB != "" {
		_, _ = disp.LogJSON(ctx, "wasteAssignB", "PATCH", "/api/v1/waste/runs/"+runB, map[string]any{
			"vehicleId": simfixture.VehWasteB,
			"driverId":  "seed_drv_6",
		}, nil)
		_, _ = disp.LogJSON(ctx, "wasteStartB", "POST", "/api/v1/waste/runs/"+runB+"/start", map[string]any{}, nil)
		d.Tel.SetMission(simfixture.VehWasteB, &telemetry.Mission{
			Waypoints: []telemetry.LatLng{
				{Lat: PlaceCalifornie[0], Lng: PlaceCalifornie[1]},
				{Lat: PlaceSidi[0], Lng: PlaceSidi[1]},
			},
			DwellSec: 50,
		})
		var progress struct {
			Stops []struct {
				StopID string `json:"stopId"`
				ID     string `json:"id"`
			} `json:"stops"`
		}
		_, _ = disp.LogJSON(ctx, "wasteProgressB", "GET", "/api/v1/waste/runs/"+runB+"/progress", nil, &progress)
		if len(progress.Stops) > 0 {
			sid := progress.Stops[0].StopID
			if sid == "" {
				sid = progress.Stops[0].ID
			}
			_, _ = disp.LogJSON(ctx, "wasteSkip", "POST",
				fmt.Sprintf("/api/v1/waste/runs/%s/stops/%s/skip", runB, sid),
				map[string]any{"reason": "simday intentional skip"}, nil)
		}
		// Complete without servicing remaining → misses.
		_, _ = disp.LogJSON(ctx, "wasteCompleteB", "POST", "/api/v1/waste/runs/"+runB+"/complete", map[string]any{}, nil)
		d.Tel.ClearMission(simfixture.VehWasteB)
	}

	_, _ = disp.LogJSON(ctx, "wasteMisses", "GET", "/api/v1/waste/misses?from="+today+"&to="+today, nil, nil)
	_, _ = disp.LogJSON(ctx, "wasteReport", "GET",
		"/api/v1/waste/reports/completion?contractId=seed_wctr_1&from="+today+"&to="+today, nil, nil)
	return nil
}
