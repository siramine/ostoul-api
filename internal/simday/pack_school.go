package simday

import (
	"context"
	"fmt"
	"time"

	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

func (d *Day) packSchool(ctx context.Context) error {
	disp := d.Actors.Dispatcher
	drv := d.Actors.Driver1
	today := time.Now().UTC().Format("2006-01-02")

	status, err := disp.LogJSON(ctx, "schoolMaterialize", "POST", "/api/v1/school/runs/materialize", map[string]any{
		"date": today,
	}, nil)
	if err != nil || status >= 300 {
		return fmt.Errorf("materialize: status=%d err=%v", status, err)
	}

	// Prefer the driver's own assigned runs (not an arbitrary admin list row).
	var mine struct {
		Items []struct {
			ID        string `json:"id"`
			DriverID  string `json:"driverId"`
			VehicleID string `json:"vehicleId"`
			RouteID   string `json:"routeId"`
			Status    string `json:"status"`
		} `json:"items"`
	}
	status, err = drv.LogJSON(ctx, "driverRunsToday", "GET", "/api/v1/school/driver/runs/today?date="+today, nil, &mine)
	if err != nil || status >= 300 {
		return fmt.Errorf("driver runs today: status=%d err=%v", status, err)
	}
	if len(mine.Items) == 0 {
		d.Log.Warn("school pack: no runs for driver1 after materialize")
		return nil
	}
	run := mine.Items[0]
	runID := run.ID
	vehID := run.VehicleID
	if vehID == "" {
		vehID = simfixture.VehSchoolMorning
	}

	status, _ = drv.LogJSON(ctx, "schoolStart", "POST", "/api/v1/school/driver/runs/"+runID+"/start", map[string]any{}, nil)
	if status >= 300 {
		return fmt.Errorf("school start: status=%d", status)
	}

	d.Tel.SetMission(vehID, &telemetry.Mission{
		Waypoints: []telemetry.LatLng{
			{Lat: PlaceCasaCentre[0], Lng: PlaceCasaCentre[1]},
			{Lat: PlaceCalifornie[0], Lng: PlaceCalifornie[1]},
			{Lat: PlaceAnfa[0], Lng: PlaceAnfa[1]},
			{Lat: PlaceSchool[0], Lng: PlaceSchool[1]},
		},
		DwellSec: 20,
	})

	var board struct {
		Stops []struct {
			ID  string `json:"id"`
			Seq int    `json:"seq"`
		} `json:"stops"`
	}
	_, _ = drv.LogJSON(ctx, "schoolBoard", "GET", "/api/v1/school/driver/runs/"+runID+"/board", nil, &board)

	for i, st := range board.Stops {
		sid := st.ID
		if sid == "" {
			continue
		}
		_ = Sleep(ctx, 25*time.Second)
		_, _ = drv.LogJSON(ctx, "schoolArrive", "POST",
			fmt.Sprintf("/api/v1/school/driver/runs/%s/stops/%s/arrive", runID, sid), nil, nil)
		if i == 1 {
			_, _ = drv.LogJSON(ctx, "schoolAttendance", "POST",
				fmt.Sprintf("/api/v1/school/driver/runs/%s/attendance", runID),
				map[string]any{"studentId": "seed_sst_2", "stopId": sid, "action": "board"}, nil)
		}
		if i == len(board.Stops)-1 {
			_, _ = drv.LogJSON(ctx, "schoolSOS", "POST",
				fmt.Sprintf("/api/v1/school/driver/runs/%s/sos", runID),
				map[string]any{"note": "simday SOS drill"}, nil)
		}
		_, _ = drv.LogJSON(ctx, "schoolDepart", "POST",
			fmt.Sprintf("/api/v1/school/driver/runs/%s/stops/%s/depart", runID, sid), nil, nil)
	}
	_, _ = drv.LogJSON(ctx, "schoolComplete", "POST", "/api/v1/school/driver/runs/"+runID+"/complete", nil, nil)
	d.Tel.ClearMission(vehID)
	return nil
}
