package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/bootstrap"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/traccar"
	"github.com/ostoul/ostoul-api/pkg/geo"
)

type seedVeh struct {
	id, plate, model, status, deviceID, serial, imei, driverID, fleetID string
	lat, lng, speed                                                     float64
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	logger := logx.New(cfg.LogLevel)
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		logger.Error("begin", "err", err)
		os.Exit(1)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := clearSeedData(ctx, tx); err != nil {
		logger.Error("cleanup", "err", err)
		os.Exit(1)
	}
	if err := insertSeedData(ctx, tx); err != nil {
		logger.Error("seed", "err", err)
		os.Exit(1)
	}
	if err := tx.Commit(ctx); err != nil {
		logger.Error("commit", "err", err)
		os.Exit(1)
	}

	if synced, err := syncTraccarDevices(ctx, pool, cfg); err != nil {
		logger.Error("traccar sync", "err", err)
		// Seed rows are already committed; warn but don't fail the seed.
		fmt.Printf("warning: traccar device sync failed: %v\n", err)
	} else if synced > 0 {
		fmt.Printf("  traccar: synced %d device mappings via DeviceService.EnsureMapping\n", synced)
	}

	n := seedCount()
	fmt.Println("seed complete (local/dev only — never run in production):")
	fmt.Println("  tenant: org_atlas")
	fmt.Printf("  vehicles/devices/drivers: %d\n", n)
	fmt.Println("  fleet/vehicles/devices/positions/trips/alerts/geofences linked")
	fmt.Println("  catalog domains seeded with matching plates, drivers, sites, models")
	fmt.Println("  daily ops: jobs, stops, messages, shifts, fuel, hitch, DVIR, gates")
	fmt.Println("  login: dispatcher@atlas-transport.ma / password")
	fmt.Println("  login: admin@atlas-transport.ma / password")
	fmt.Println("  login: viewer@atlas-transport.ma / password")
	fmt.Println("  login: driver@atlas-transport.ma / password  (My Jobs)")
	fmt.Println("  production first Admin: go run ./cmd/bootstrap (see docs/deploy.md)")
}

// clearSeedData removes prior demo rows (seed_* and traccar: positions) in
// child→parent order so re-seeding is idempotent.
func clearSeedData(ctx context.Context, tx pgx.Tx) error {
	queries := []string{
		`DELETE FROM job_pods WHERE id LIKE 'seed_%' OR job_id LIKE 'seed_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM job_events WHERE id LIKE 'seed_%' OR job_id LIKE 'seed_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM job_stops WHERE id LIKE 'seed_%' OR job_id LIKE 'seed_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM jobs WHERE id LIKE 'seed_%' OR id LIKE 'job_demo_%'`,
		`DELETE FROM fuel_logs WHERE id LIKE 'seed_%'`,
		`DELETE FROM driver_shifts WHERE id LIKE 'seed_%'`,
		`DELETE FROM dvir_defects WHERE submission_id LIKE 'seed_%'`,
		`DELETE FROM dvir_submissions WHERE id LIKE 'seed_%'`,
		`DELETE FROM driver_messages WHERE id LIKE 'seed_%'`,
		`DELETE FROM notifications WHERE id LIKE 'seed_%' OR source_id LIKE 'seed_%'`,
		`DELETE FROM positions WHERE id LIKE 'seed_%' OR id LIKE 'traccar:%'`,
		`DELETE FROM webhook_deliveries WHERE id LIKE 'seed_%' OR webhook_id LIKE 'seed_%'`,
		`DELETE FROM alerts WHERE id LIKE 'seed_%'`,
		`DELETE FROM trips WHERE id LIKE 'seed_%'`,
		`DELETE FROM geofence_events WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicle_geofence_state WHERE geofence_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM geofences WHERE id LIKE 'seed_%'`,
		`DELETE FROM device_assignments WHERE device_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%' OR id LIKE 'asg_backfill_seed_%' OR id LIKE 'asg_seed_%'`,
		`DELETE FROM vehicle_current_state WHERE vehicle_id LIKE 'seed_%'`,
		`DELETE FROM device_mappings WHERE ostoul_device_id LIKE 'seed_%'`,
		`DELETE FROM devices WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicles WHERE id LIKE 'seed_%'`,
		`DELETE FROM fleets WHERE id LIKE 'seed_%'`,
		`DELETE FROM co_driver_pairs WHERE id LIKE 'seed_%'`,
		`DELETE FROM work_orders WHERE id LIKE 'seed_%'`,
		`DELETE FROM compliance_docs WHERE id LIKE 'seed_%'`,
		`DELETE FROM ifta_crossings WHERE id LIKE 'seed_%'`,
		`DELETE FROM assets WHERE id LIKE 'seed_%'`,
		`DELETE FROM drivers WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicle_classes WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicle_groups WHERE id LIKE 'seed_%'`,
		`DELETE FROM sites WHERE id LIKE 'seed_%'`,
		`DELETE FROM webhooks WHERE id LIKE 'seed_%'`,
		`DELETE FROM ota_campaigns WHERE id LIKE 'seed_%'`,
		`DELETE FROM firmware_releases WHERE id LIKE 'seed_%'`,
		`DELETE FROM device_models WHERE id LIKE 'seed_%'`,
		`DELETE FROM org_users WHERE id LIKE 'seed_%' OR id IN ('user_dispatcher','user_viewer','user_admin','user_driver')`,
		`DELETE FROM tenant_memberships WHERE user_id = 'user_driver'`,
		`DELETE FROM users WHERE id = 'user_driver'`,
		`UPDATE users SET driver_id='' WHERE driver_id LIKE 'seed_%'`,
		`DELETE FROM api_keys WHERE id LIKE 'seed_%'`,
		`DELETE FROM audit_entries WHERE id LIKE 'seed_%'`,
		`DELETE FROM feature_flags WHERE id LIKE 'seed_%'`,
		`DELETE FROM gdpr_requests WHERE id LIKE 'seed_%'`,
		`DELETE FROM sso_connections WHERE id LIKE 'seed_%'`,
		`DELETE FROM alert_rules WHERE id LIKE 'seed_%'`,
	}
	for _, q := range queries {
		if _, err := tx.Exec(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

func insertSeedData(ctx context.Context, tx pgx.Tx) error {
	const tenant = "org_atlas"
	now := time.Now().UTC()

	// Migration 000040 purges seed logins from goose Ups; recreate them for local/dev only.
	if err := bootstrap.EnsureDevSeedLogins(ctx, tx); err != nil {
		return fmt.Errorf("dev seed logins: %w", err)
	}

	// Stable IDs used across tables.
	const (
		fleetID      = "seed_flt_casa"
		fleetNorthID = "seed_flt_north"

		clsVan    = "seed_cls_1"
		clsReefer = "seed_cls_2"
		clsHeavy  = "seed_cls_3"

		grpCasa    = "seed_grp_1"
		grpCoastal = "seed_grp_2"
		grpNorth   = "seed_grp_3"

		siteCasa    = "seed_site_1"
		siteTangier = "seed_site_2"
		siteRabat   = "seed_site_3"

		drvYoussef = "seed_drv_1"
		drvSalma   = "seed_drv_2"
		drvKarim   = "seed_drv_3"
		drvOmar    = "seed_drv_4"
		drvRachid  = "seed_drv_5"
		drvFZ      = "seed_drv_6"

		veh1 = "seed_veh_1"
		veh2 = "seed_veh_2"
		veh3 = "seed_veh_3"
		veh4 = "seed_veh_4"
		veh5 = "seed_veh_5"
		veh6 = "seed_veh_6"
		veh7 = "seed_veh_7"
		veh8 = "seed_veh_8"

		dev1 = "seed_dev_1"
		dev2 = "seed_dev_2"
		dev3 = "seed_dev_3"
		dev4 = "seed_dev_4"
		dev5 = "seed_dev_5"
		dev6 = "seed_dev_6"
		dev7 = "seed_dev_7"
		dev8 = "seed_dev_8"

		gfCasa = "seed_gf_1"
		gfPort = "seed_gf_2"
		gfYard = "seed_gf_3"

		modelT400    = "OST-T400"
		modelT200    = "OST-T200"
		fwT400Stable = "2.4.1"
		fwT400Staged = "2.4.2"
		fwT200       = "2.2.8"
	)

	plate := map[string]string{
		veh1: "45219-A-6",
		veh2: "22841-B-1",
		veh3: "51120-C-16",
		veh4: "33450-D-6",
		veh5: "88710-A-7",
		veh6: "10234-B-6",
		veh7: "66102-C-1",
		veh8: "19002-A-16",
	}

	mustExec := func(sql string, args ...any) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}

	// --- org catalog (auth-linked dispatcher/viewer/admin come from EnsureDevSeedLogins) ---
	if err := mustExec(`
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active) VALUES
		('seed_ou_2',$1,NULL,'Sara Idrissi','ops@atlas-transport.ma','Fleet Manager','active',true,'1h ago'),
		('seed_ou_3',$1,NULL,'Younes Benali','finance@atlas-transport.ma','Viewer','invited',false,'—')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO sites (id, tenant_id, name, type, address, city, contact, vehicles_present, hours, x, y) VALUES
		($2,$1,'Casablanca DC','depot','Bd Zerktouni','Casablanca','+212522000111',3,'24/7',22,40),
		($3,$1,'Tangier Med','port','Port Complex','Tangier','+212539000222',1,'06:00–22:00',31,9),
		($4,$1,'Rabat Hub','hub','Agdal','Rabat','+212537000333',2,'07:00–19:00',22,29)
	`, tenant, siteCasa, siteTangier, siteRabat); err != nil {
		return err
	}

	// Class counts: van=3 (veh1,4,7), reefer=1 (veh2), heavy=4 (veh3,5,6,8)
	if err := mustExec(`
		INSERT INTO vehicle_classes (id, tenant_id, name, capacity, fuel_type, marker_color, vehicle_count) VALUES
		($2,$1,'Cargo Van','1.2 t','Diesel','#2f9e44',3),
		($3,$1,'Refrigerated','3.5 t','Diesel','#1971c2',1),
		($4,$1,'Heavy Truck','18 t','Diesel','#e03131',4)
	`, tenant, clsVan, clsReefer, clsHeavy); err != nil {
		return err
	}

	// Groups: Casa metro=4 (veh1,4,6,7), coastal child=2 (veh2,8), north=2 (veh3,5)
	if err := mustExec(`
		INSERT INTO vehicle_groups (id, tenant_id, name, parent, manager, vehicle_count, region) VALUES
		($2,$1,'Casablanca Metro','','Amine Kaabouch',4,'MA-CAS'),
		($3,$1,'Coastal Distribution',$2,'Salma Bennani',2,'MA-RBA'),
		($4,$1,'North Corridor','','Karim Tazi',2,'MA-TNG')
	`, tenant, grpCasa, grpCoastal, grpNorth); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO device_models (id, tenant_id, name, manufacturer, protocol, decoder, capabilities, firmware_compat) VALUES
		('seed_dm_1',$1,$2,'Ostoul','Ostoul-TCP','v3','ignition,fuel,can','2.4.x'),
		('seed_dm_2',$1,$3,'Ostoul','Ostoul-TCP','v2','ignition,gps','2.2.x')
	`, tenant, modelT400, modelT200); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO firmware_releases (id, tenant_id, version, model, rollout, size, released, notes) VALUES
		('seed_fw_1',$1,$2,$3,'stable','4.2 MB','2026-06-01','Fuel sampling fix'),
		('seed_fw_2',$1,$4,$3,'staged','4.3 MB','2026-07-10','CAN debounce'),
		('seed_fw_3',$1,$5,$6,'stable','3.1 MB','2026-05-15','Baseline GPS stack')
	`, tenant, fwT400Stable, modelT400, fwT400Staged, fwT200, modelT200); err != nil {
		return err
	}

	// --- drivers (one per vehicle; curated names + generated Moroccan names) ---
	vehicleCount := seedCount()
	driverCount := vehicleCount
	if driverCount < 8 {
		driverCount = 8
	}
	if err := mustExec(`
		INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip) VALUES
		($2,$1,'Youssef El Amrani','on-duty',$8,'+212661204418','valid',92,'2h ago'),
		($3,$1,'Salma Bennani','on-duty',$9,'+212662881190','valid',88,'45m ago'),
		($4,$1,'Karim Tazi','off-duty',$10,'+212670441221','expiring',74,'1d ago'),
		($5,$1,'Omar El Fassi','on-duty',$11,'+212661998877','valid',81,'3h ago'),
		($6,$1,'Rachid Mansouri','on-duty',$8,'+212661555010','valid',85,'2h ago'),
		($7,$1,'Fatima Zahra Benali','rest',$9,'+212662555020','valid',90,'45m ago')
	`, tenant, drvYoussef, drvSalma, drvKarim, drvOmar, drvRachid, drvFZ,
		plate[veh1], plate[veh2], plate[veh3], plate[veh8]); err != nil {
		return err
	}
	for i := 7; i <= driverCount; i++ {
		status := []string{"on-duty", "on-duty", "off-duty", "rest"}[(i-1)%4]
		license := "valid"
		if i%17 == 0 {
			license = "expiring"
		}
		name := seedDriverName(i)
		phone := fmt.Sprintf("+2126%08d", 10000000+i)
		if err := mustExec(`
			INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip)
			VALUES ($1,$2,$3,$4,'',$5,$6,$7,'—')`,
			fmt.Sprintf("seed_drv_%d", i), tenant, name, status, phone, license, 60+(i%40)); err != nil {
			return err
		}
	}

	if err := mustExec(`
		INSERT INTO fleets (id, tenant_id, name, region) VALUES
		($1,$2,$3,$4),
		($5,$2,$6,$7)`,
		fleetID, tenant, "Casablanca Metro", "MA-CAS",
		fleetNorthID, "North Corridor", "MA-TNG"); err != nil {
		return err
	}

	type veh = seedVeh
	// Curated demo vehicles each have an assigned driver (incl. co-drivers on 1–2).
	vehicles := []veh{
		{veh1, plate[veh1], "Renault Master", "moving", dev1, "OST-8821", "356938035643801", drvYoussef, fleetID, 33.5731, -7.5898, 68},
		{veh2, plate[veh2], "Iveco Daily", "moving", dev2, "OST-7710", "356938035643802", drvSalma, fleetID, 33.9716, -6.8498, 82},
		{veh3, plate[veh3], "Mercedes Actros", "idling", dev3, "OST-9002", "356938035643803", drvKarim, fleetNorthID, 35.7595, -5.8340, 0},
		{veh4, plate[veh4], "Ford Transit", "parked", dev4, "OST-4412", "356938035643804", "seed_drv_7", fleetID, 34.0209, -6.8416, 0},
		{veh5, plate[veh5], "Scania R450", "offline", dev5, "OST-5501", "356938035643805", "seed_drv_8", fleetNorthID, 31.6295, -7.9811, 0},
		{veh6, plate[veh6], "Volvo FH", "maintenance", dev6, "OST-6608", "356938035643806", drvRachid, fleetID, 33.5950, -7.6180, 0},
		{veh7, plate[veh7], "Peugeot Partner", "critical", dev7, "OST-7703", "356938035643807", drvFZ, fleetID, 33.5880, -7.6110, 12},
		{veh8, plate[veh8], "MAN TGX", "moving", dev8, "OST-8809", "356938035643808", drvOmar, fleetNorthID, 30.4278, -9.5981, 74},
	}

	models := []string{
		"Renault Master", "Iveco Daily", "Mercedes Actros", "Ford Transit",
		"Scania R450", "Volvo FH", "Peugeot Partner", "MAN TGX",
		"Isuzu NPR", "DAF XF",
	}
	hubs := [][2]float64{
		{33.5731, -7.5898}, {33.9716, -6.8498}, {35.7595, -5.8340},
		{34.0209, -6.8416}, {31.6295, -7.9811}, {30.4278, -9.5981},
		{33.5950, -7.6180}, {34.2610, -6.5802},
	}
	series := []string{"A-6", "B-1", "C-16", "D-6", "A-7", "B-6", "C-1", "A-16"}
	for n := len(vehicles) + 1; n <= vehicleCount; n++ {
		vid := fmt.Sprintf("seed_veh_%d", n)
		did := fmt.Sprintf("seed_dev_%d", n)
		hub := hubs[(n-1)%len(hubs)]
		lat := hub[0] + float64((n%17)-8)*0.012
		lng := hub[1] + float64((n%13)-6)*0.012
		fleet := fleetID
		if n%3 == 0 {
			fleet = fleetNorthID
		}
		drv := fmt.Sprintf("seed_drv_%d", n)
		pl := fmt.Sprintf("%05d-%s", 20000+n, series[(n-1)%len(series)])
		imei := fmt.Sprintf("%015d", 356938035643800+n)
		vehicles = append(vehicles, veh{
			id: vid, plate: pl, model: models[(n-1)%len(models)], status: "moving",
			deviceID: did, serial: fmt.Sprintf("OST-%04d", 9000+n), imei: imei,
			driverID: drv, fleetID: fleet, lat: lat, lng: lng, speed: 40 + float64(n%50),
		})
		_ = mustExec(`UPDATE drivers SET vehicle_plate=$3 WHERE id=$1 AND tenant_id=$2 AND vehicle_plate=''`,
			drv, tenant, pl)
	}
	// Link primary plates for curated vehicles (overrides co-driver plate sharing on seed_drv_5/6).
	for _, v := range vehicles[:min(8, len(vehicles))] {
		if v.driverID == "" {
			continue
		}
		_ = mustExec(`UPDATE drivers SET vehicle_plate=$3 WHERE id=$1 AND tenant_id=$2`,
			v.driverID, tenant, v.plate)
	}
	parkedTarget := max(2, vehicleCount/20) // ~5% — 2 for 50, 25 for 500
	maintTarget := max(1, vehicleCount/50)  // ~2% — 1 for 50, 10 for 500
	applyLoadStatuses(vehicles, parkedTarget, maintTarget)

	t400Count, t200Count := 0, 0
	for i, v := range vehicles {
		if err := mustExec(`
			INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			v.id, tenant, v.fleetID, v.plate, v.model, v.status, v.deviceID, v.driverID, now); err != nil {
			return err
		}
		state := "online"
		switch v.status {
		case "offline":
			state = "offline"
		case "maintenance":
			state = "delayed"
		}
		// Critical / every 50th vehicle uses older T200; others on T400 stable.
		model, firmware := modelT400, fwT400Stable
		if v.id == veh7 || (i > 0 && (i+1)%50 == 7) {
			model, firmware = modelT200, fwT200
			t200Count++
		} else {
			t400Count++
		}
		if err := mustExec(`
			INSERT INTO devices (id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			v.deviceID, tenant, v.imei, v.serial, model, v.id, state, firmware, now); err != nil {
			return err
		}
		// device_mappings are created via DeviceService.EnsureMapping (shared with Provision)
		// when OSTOUL_TRACCAR_API_TOKEN is set — no placeholder Traccar IDs.
		if err := mustExec(`
			INSERT INTO device_assignments (id, tenant_id, device_id, vehicle_id, assigned_at, actor_id, reason)
			VALUES ($1,$2,$3,$4,$5,'system','seed')`,
			"asg_"+v.deviceID, tenant, v.deviceID, v.id, now); err != nil {
			return err
		}
		presence, motion, override := seedPresenceMotion(v.status)
		if err := mustExec(`
			INSERT INTO vehicle_current_state (
				vehicle_id, tenant_id, presence, motion, lat, lng, speed_kmh, ignition, heading,
				last_event_at, last_position_at, override_status, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,90,$9,$9,$10,$11)`,
			v.id, tenant, presence, motion, v.lat, v.lng, v.speed,
			v.status == "moving" || v.status == "idling" || v.status == "critical" || v.status == "maintenance",
			now, override, now); err != nil {
			return err
		}
		ignition := v.status == "moving" || v.status == "idling" || v.status == "critical"
		city := cityFromLatLng(v.lat, v.lng)
		fuel := 35.0 + float64(i%6)*10  // 35–85
		odo := 40000.0 + float64(i)*175 // ~40k–127k across 500
		attrs, err := json.Marshal(map[string]any{
			"city":     city,
			"fuel":     fuel,
			"odometer": odo,
		})
		if err != nil {
			return err
		}
		recordedAt := now
		if v.status == "offline" {
			recordedAt = now.Add(-20 * time.Minute)
		} else if i == 3 {
			recordedAt = now.Add(-5 * time.Minute)
		}
		if err := mustExec(`
			INSERT INTO positions (id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m, ignition, recorded_at, received_at, attributes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,40,$9,$10,$11,$12::jsonb)`,
			"seed_pos_"+v.id, tenant, v.deviceID, v.id, v.lat, v.lng, v.speed, 90.0, ignition, recordedAt, now, string(attrs)); err != nil {
			return err
		}
	}

	casaCount, northCount := 0, 0
	for _, v := range vehicles {
		if v.fleetID == fleetNorthID {
			northCount++
		} else {
			casaCount++
		}
	}
	if err := mustExec(`
		UPDATE vehicle_classes SET vehicle_count=$2 WHERE id=$1`, clsVan, vehicleCount/3); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_classes SET vehicle_count=$2 WHERE id=$1`, clsReefer, vehicleCount/10); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_classes SET vehicle_count=$2 WHERE id=$1`, clsHeavy, vehicleCount-vehicleCount/3-vehicleCount/10); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_groups SET vehicle_count=$2 WHERE id=$1`, grpCasa, casaCount*2/3); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_groups SET vehicle_count=$2 WHERE id=$1`, grpCoastal, casaCount-casaCount*2/3); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_groups SET vehicle_count=$2 WHERE id=$1`, grpNorth, northCount); err != nil {
		return err
	}
	// Geofences aligned with vehicle positions near Casa DC / Tangier port.
	// Includes a polygon yard so map draw/edit has a non-circle fixture (I4).
	if err := mustExec(`
		INSERT INTO geofences (id, tenant_id, name, shape, active, center_lat, center_lng, radius_m, ring)
		VALUES
		($2,$1,'Casablanca DC','circle',true,33.58,-7.62,1500,'[]'::jsonb),
		($3,$1,'Port Approach','circle',true,35.78,-5.80,2000,'[]'::jsonb),
		($4,$1,'Casa Yard','polygon',true,33.575,-7.615,NULL,
		 '[{"lat":33.572,"lng":-7.620},{"lat":33.572,"lng":-7.610},{"lat":33.578,"lng":-7.610},{"lat":33.578,"lng":-7.620}]'::jsonb)
	`, tenant, gfCasa, gfPort, gfYard); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO vehicle_geofence_state (tenant_id, vehicle_id, geofence_id, inside, updated_at) VALUES
		($1,$2,$3,true,$4),
		($1,$5,$3,true,$4),
		($1,$6,$3,true,$4),
		($1,$7,$8,true,$4),
		($1,$2,$9,true,$4)
	`, tenant, veh1, gfCasa, now, veh6, veh7, veh3, gfPort, gfYard); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO geofence_events (id, tenant_id, geofence_id, vehicle_id, event_type, occurred_at) VALUES
		('seed_gfe_1',$1,$2,$3,'entered',$4),
		('seed_gfe_2',$1,$2,$5,'entered',$6),
		('seed_gfe_3',$1,$7,$8,'entered',$9),
		('seed_gfe_4',$1,$10,$3,'exited',$11)
	`, tenant, gfCasa, veh1, now.Add(-90*time.Minute),
		veh7, now.Add(-40*time.Minute),
		gfPort, veh3, now.Add(-3*time.Hour),
		gfYard, now.Add(-70*time.Minute)); err != nil {
		return err
	}

	// Trips share driver_id with the assigned vehicle driver.
	tripStart := now.Add(-2 * time.Hour)
	tripEarlier := now.Add(-8 * time.Hour)
	if err := mustExec(`
		INSERT INTO trips (id, tenant_id, vehicle_id, driver_id, status, started_at, ended_at, distance_km) VALUES
		('seed_trip_1',$1,$2,$3,'active',$4,NULL,42.5),
		('seed_trip_2',$1,$5,$6,'active',$4,NULL,88.0),
		('seed_trip_3',$1,$7,$8,'completed',$9,$4,210.4)
	`, tenant, veh1, drvYoussef, tripStart, veh2, drvSalma, veh8, drvOmar, tripEarlier); err != nil {
		return err
	}

	// Breadcrumb polylines for trip playback (I3).
	byID := map[string]veh{}
	for _, v := range vehicles {
		byID[v.id] = v
	}
	routes := []struct {
		tripID      string
		v           veh
		from, to    time.Time
		n           int
		path        [][2]float64
		syncLivePos bool
	}{
		{"seed_trip_1", byID[veh1], tripStart, now, 10, [][2]float64{
			{33.5731, -7.5898}, {33.65, -7.40}, {33.80, -7.20}, {33.95, -7.00}, {34.02, -6.84},
		}, true},
		{"seed_trip_2", byID[veh2], tripStart, now, 10, [][2]float64{
			{33.9716, -6.8498}, {34.10, -6.70}, {34.30, -6.50}, {34.50, -6.20}, {34.70, -5.95},
		}, true},
		{"seed_trip_3", byID[veh8], tripEarlier, tripStart, 12, [][2]float64{
			{30.4278, -9.5981}, {30.80, -9.20}, {31.20, -8.80}, {31.60, -8.40}, {32.00, -8.00}, {32.50, -7.70},
		}, false},
	}
	for _, rt := range routes {
		dist := pathDistanceKm(rt.path)
		if err := insertTripBreadcrumbs(mustExec, tenant, rt.tripID, rt.v.id, rt.v.deviceID, rt.v.speed, rt.from, rt.to, rt.n, rt.path, rt.syncLivePos); err != nil {
			return err
		}
		if err := mustExec(`UPDATE trips SET distance_km=$2 WHERE id=$1`, rt.tripID, dist); err != nil {
			return err
		}
	}

	ackAt := now.Add(-2 * time.Minute)
	resAt := now.Add(-1 * time.Minute)
	if err := mustExec(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at,
			acknowledged_at, resolved_at, acknowledged_by, resolved_by) VALUES
		('seed_al_1',$1,'critical','harsh_braking',$2,'active','dispatcher@atlas-transport.ma',$3,NULL,NULL,'',''),
		('seed_al_2',$1,'warning','overspeed',$4,'active','ops@atlas-transport.ma',$5,NULL,NULL,'',''),
		('seed_al_3',$1,'warning','idle_timeout',$6,'acknowledged','dispatcher@atlas-transport.ma',$7,$8,NULL,'dispatcher@atlas-transport.ma',''),
		('seed_al_4',$1,'info','ignition_on',$9,'resolved','',$10,$11,$12,'dispatcher@atlas-transport.ma','dispatcher@atlas-transport.ma'),
		('seed_al_5',$1,'critical','power_disconnect',$13,'active','ops@atlas-transport.ma',$14,NULL,NULL,'',''),
		('seed_al_6',$1,'info','geofence_enter',$15,'active','dispatcher@atlas-transport.ma',$16,NULL,NULL,'',''),
		('seed_al_7',$1,'info','geofence_exit',$17,'resolved','',$18,$19,$20,'dispatcher@atlas-transport.ma','dispatcher@atlas-transport.ma')
	`, tenant,
		veh7, now.Add(-1*time.Minute),
		veh2, now.Add(-2*time.Minute),
		veh3, now.Add(-3*time.Minute), ackAt,
		veh1, now.Add(-4*time.Minute), ackAt, resAt,
		veh5, now.Add(-5*time.Minute),
		veh1, now.Add(-90*time.Minute),
		veh1, now.Add(-70*time.Minute), ackAt, resAt); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO alert_rules (id, tenant_id, name, rule_type, threshold, active) VALUES
		('seed_rule_1',$1,'City overspeed','overspeed',90,true),
		('seed_rule_2',$1,'Idle watch','idle_timeout',15,true),
		('seed_rule_3',$1,'Harsh braking','harsh_braking',1,true)
	`, tenant); err != nil {
		return err
	}

	// Assets: assigned_vehicle is plate; site names match sites.name exactly.
	if err := mustExec(`
		INSERT INTO assets (id, tenant_id, name, type, plate, assigned_vehicle, site, status) VALUES
		('seed_ast_1',$1,'Reefer Unit A','trailer','TRL-100',$2,'Casablanca DC','active'),
		('seed_ast_2',$1,'Liftgate Kit','equipment','','','Rabat Hub','idle'),
		('seed_ast_3',$1,'Spare Dolly','dolly','','','Tangier Med','maintenance')
	`, tenant, plate[veh1]); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO co_driver_pairs (id, tenant_id, primary_driver, co_driver, vehicle, effective_from, effective_to, status) VALUES
		('seed_pair_1',$1,'Youssef El Amrani','Rachid Mansouri',$2,'2026-01-01','','active'),
		('seed_pair_2',$1,'Salma Bennani','Fatima Zahra Benali',$3,'2026-06-01','2026-12-31','scheduled')
	`, tenant, plate[veh1], plate[veh2]); err != nil {
		return err
	}

	// Work orders for vehicles currently in maintenance / offline / critical.
	if err := mustExec(`
		INSERT INTO work_orders (id, tenant_id, vehicle, type, priority, due, assignee, status, cost) VALUES
		('seed_wo_1',$1,$2,'Preventive service','High','2026-07-28','Workshop Casa','scheduled','2,400'),
		('seed_wo_2',$1,$3,'Battery replace','Medium','2026-08-02','North Depot','due-soon','850'),
		('seed_wo_3',$1,$4,'Brake inspection','High','2026-07-26','Workshop Casa','in-progress','1,200')
	`, tenant, plate[veh6], plate[veh5], plate[veh7]); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO compliance_docs (id, tenant_id, entity, entity_type, doc, expiry, status) VALUES
		('seed_cd_1',$1,$2,'vehicle','Registration','2027-03','valid'),
		('seed_cd_2',$1,'Youssef El Amrani','driver','License C','2027-05','valid'),
		('seed_cd_3',$1,$3,'vehicle','Technical inspection','2026-08','expiring'),
		('seed_cd_4',$1,'Karim Tazi','driver','License C','2026-09','expiring')
	`, tenant, plate[veh1], plate[veh3]); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO ifta_crossings (id, tenant_id, plate, from_juris, to_juris, date, odo) VALUES
		('seed_ifta_1',$1,$2,'MA-CAS','MA-AGD','2026-07-25','210442'),
		('seed_ifta_2',$1,$3,'MA-RBA','MA-KEN','2026-07-24','88210')
	`, tenant, plate[veh8], plate[veh2]); err != nil {
		return err
	}

	// OTA targets match device model counts.
	if err := mustExec(`
		INSERT INTO ota_campaigns (id, tenant_id, name, model, firmware, targets, progress, success, failed, status, created_by) VALUES
		('seed_ota_1',$1,'July T400 rollout',$2,$3,$4,55,3,1,'running','Amine Kaabouch'),
		('seed_ota_2',$1,'T200 baseline',$5,$6,$7,100,1,0,'completed','System')
	`, tenant, modelT400, fwT400Staged, t400Count, modelT200, fwT200, t200Count); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO webhooks (id, tenant_id, name, endpoint, events, active, success_rate, last_delivery, deliveries) VALUES
		('seed_wh_1',$1,'Dispatch Slack','https://hooks.example/slack','alert.created,trip.ended,geofence.entered,geofence.exited,overspeed.detected',true,99.2,'2m ago',1280),
		('seed_wh_2',$1,'ERP Sync','https://erp.example/ostoul','vehicle.updated,geofence.entered',true,97.5,'11m ago',440)
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO api_keys (id, tenant_id, name, prefix, scopes, created, last_used, status) VALUES
		('seed_key_1',$1,'Ingest','ost_live_ab','positions:write','2026-01-12','2m ago','active'),
		('seed_key_2',$1,'Reports','ost_live_cd','trips:read,alerts:read','2026-03-01','1d ago','active')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO audit_entries (id, tenant_id, actor, action, entity, time, ip) VALUES
		('seed_aud_1',$1,'dispatcher@atlas-transport.ma','alert.acknowledge','seed_al_3','10m ago','41.140.1.22'),
		('seed_aud_2',$1,'ops@atlas-transport.ma','vehicle.update',$2,'1h ago','41.140.1.30'),
		('seed_aud_3',$1,'dispatcher@atlas-transport.ma','driver.assign',$3,'2h ago','41.140.1.22')
	`, tenant, veh1, drvYoussef); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO feature_flags (id, tenant_id, name, env, enabled, rollout_pct, owner, updated) VALUES
		('seed_ff_1',$1,'live-map-heatmap','prod',true,100,'platform','2026-07-01'),
		('seed_ff_2',$1,'ota-auto-retry','prod',false,25,'devices','2026-07-20'),
		('seed_ff_3',$1,'ota.enabled','prod',true,100,'platform','2026-08-01'),
		('seed_ff_4',$1,'experimental.ws_fleet','prod',true,100,'platform','2026-08-01')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO gdpr_requests (id, tenant_id, type, subject, status, requested, due) VALUES
		('seed_gdpr_1',$1,'export','driver:seed_drv_1','queued','2026-07-20','2026-07-27'),
		('seed_gdpr_2',$1,'deletion','user:finance@atlas-transport.ma','queued','2026-07-24','2026-08-01')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO sso_connections (id, tenant_id, name, protocol, status, domain, last_sync, metadata_url) VALUES
		('seed_sso_1',$1,'Atlas Entra ID','oidc','active','atlas-transport.ma','1h ago','https://login.microsoftonline.com/common/v2.0/.well-known/openid-configuration'),
		('seed_sso_2',$1,'Partner SAML','saml','disabled','partners.ma','—','')
	`, tenant); err != nil {
		return err
	}

	return seedDailyOps(mustExec, tenant, now, drvYoussef, drvSalma, drvKarim, veh1, veh2, veh6, veh8)
}

// seedDailyOps inserts dispatch demo rows tied to curated seed_* vehicles/drivers.
func seedDailyOps(
	mustExec func(string, ...any) error,
	tenant string,
	now time.Time,
	drvYoussef, drvSalma, drvKarim, veh1, veh2, veh6, veh8 string,
) error {
	const (
		jobAssigned   = "seed_job_1"
		jobUnassigned = "seed_job_2"
		jobActive     = "seed_job_3"
		jobLate       = "seed_job_4"
		astTrailer    = "seed_ast_1"
		drvOmar       = "seed_drv_4"
		passHash      = "$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu" // password
	)

	// Driver login linked to Youssef (My Jobs / Inbox).
	if err := mustExec(`
		INSERT INTO users (id, email, name, password_hash, status, driver_id) VALUES
		('user_driver','driver@atlas-transport.ma','Youssef El Amrani',$1,'active',$2)
		ON CONFLICT (id) DO UPDATE SET
			email=EXCLUDED.email, name=EXCLUDED.name, password_hash=EXCLUDED.password_hash,
			status=EXCLUDED.status, driver_id=EXCLUDED.driver_id`,
		passHash, drvYoussef); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES
		($1,'user_driver','Driver')
		ON CONFLICT DO NOTHING`, tenant); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active) VALUES
		('user_driver',$1,'user_driver','Youssef El Amrani','driver@atlas-transport.ma','Driver','active',false,'now')
		ON CONFLICT (id) DO UPDATE SET
			user_id=EXCLUDED.user_id, name=EXCLUDED.name, email=EXCLUDED.email, role=EXCLUDED.role, status=EXCLUDED.status`,
		tenant); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE vehicles SET hitch_asset_id=$3, updated_at=$4
		WHERE id=$1 AND tenant_id=$2`, veh1, tenant, astTrailer, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_shifts (id, tenant_id, driver_id, start_at, end_at, status, notes) VALUES
		('seed_shift_1',$1,$2,$3,$4,'available','Day shift'),
		('seed_shift_2',$1,$5,$6,$7,'available','Earlier window (ended)')`,
		tenant, drvYoussef, now.Add(-2*time.Hour), now.Add(6*time.Hour),
		drvSalma, now.Add(-10*time.Hour), now.Add(-2*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO jobs (id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, asset_id,
			notes, created_by, scheduled_start, scheduled_end, created_at, updated_at) VALUES
		($2,$1,'JOB-1001','Marjane Casa','High','assigned',$3,$4,$5,
			'Demo assigned job with hitch','seed',$6,$7,$8,$8),
		($9,$1,'JOB-1002','Carrefour Rabat','Medium','unassigned','','','',
			'Demo unassigned job','seed',$10,$11,$8,$8),
		($12,$1,'JOB-1003','Port Tanger','High','in_progress',$13,$14,'',
			'Demo in-progress job','seed',$15,$16,$8,$8),
		($17,$1,'JOB-1004','Late drop Casa','High','assigned',$18,$19,'',
			'Demo late stop for exceptions board','seed',$20,$21,$8,$8)`,
		tenant,
		jobAssigned, veh1, drvYoussef, astTrailer, now.Add(1*time.Hour), now.Add(6*time.Hour), now,
		jobUnassigned, now.Add(2*time.Hour), now.Add(8*time.Hour),
		jobActive, veh8, drvOmar, now.Add(-1*time.Hour), now.Add(4*time.Hour),
		jobLate, veh2, drvSalma, now.Add(-2*time.Hour), now.Add(1*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, address, lat, lng, window_start, window_end, status) VALUES
		('seed_jstop_1a',$1,$2,0,'pickup','Depot Casa',33.5731,-7.5898,$3,$4,'pending'),
		('seed_jstop_1b',$1,$2,1,'delivery','Marjane Californie',33.5550,-7.6400,$5,$6,'pending'),
		('seed_jstop_3a',$1,$7,0,'pickup','Yard Tanger',35.7595,-5.8340,$8,$9,'arrived'),
		('seed_jstop_3b',$1,$7,1,'delivery','Port Tanger Med',35.8900,-5.5000,$10,$11,'pending'),
		('seed_jstop_4a',$1,$12,0,'delivery','Sidi Maarouf Hub',33.5400,-7.6400,$13,$14,'pending')`,
		tenant,
		jobAssigned, now.Add(1*time.Hour), now.Add(2*time.Hour), now.Add(3*time.Hour), now.Add(5*time.Hour),
		jobActive, now.Add(-30*time.Minute), now.Add(30*time.Minute), now.Add(1*time.Hour), now.Add(3*time.Hour),
		jobLate, now.Add(-3*time.Hour), now.Add(-30*time.Minute)); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE job_stops SET arrived_at=$3 WHERE id='seed_jstop_3a' AND tenant_id=$1 AND job_id=$2`,
		tenant, jobActive, now.Add(-20*time.Minute)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO job_events (id, tenant_id, job_id, stop_id, type, actor_id, payload, at) VALUES
		('seed_jevt_1',$1,$2,'','job.created','seed','{"reference":"JOB-1001"}'::jsonb,$3),
		('seed_jevt_2',$1,$2,'','job.assigned','seed','{"vehicleId":"seed_veh_1","driverId":"seed_drv_1"}'::jsonb,$3),
		('seed_jevt_3',$1,$4,'seed_jstop_3a','stop.arrived','seed','{}'::jsonb,$5),
		('seed_jevt_4',$1,$6,'','job.assigned','seed','{"vehicleId":"seed_veh_2","driverId":"seed_drv_2"}'::jsonb,$3)`,
		tenant, jobAssigned, now.Add(-10*time.Minute), jobActive, now.Add(-20*time.Minute), jobLate); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_messages (id, tenant_id, driver_id, body, channel, status, created_by, created_at, job_id, direction) VALUES
		('seed_msg_1',$1,$2,'Please confirm ETA at Marjane.','log','recorded','user_dispatcher',$3,$4,'to_driver'),
		('seed_msg_2',$1,$2,'On site in ~20 min.','log','recorded','user_driver',$5,$4,'from_driver'),
		('seed_msg_3',$1,$6,'Gate code for Port Med is 4419.','log','recorded','user_dispatcher',$3,$7,'to_driver')`,
		tenant, drvYoussef, now.Add(-25*time.Minute), jobAssigned, now.Add(-20*time.Minute),
		drvOmar, jobActive); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO fuel_logs (id, tenant_id, vehicle_id, job_id, liters, cost_mad, odometer, notes, logged_by, logged_at, variance_l, variance_tip) VALUES
		('seed_fuel_1',$1,$2,$3,62.5,780,40120,'Seed refill near Casa DC','user_driver',$4,4.2,'4.2 L above last trip fuel used (58.3 L)'),
		('seed_fuel_2',$1,$5,'',48.0,600,88250,'North corridor top-up','seed',$6,NULL,'')`,
		tenant, veh1, jobAssigned, now.Add(-40*time.Minute), veh8, now.Add(-5*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO dvir_templates (id, tenant_id, name, items, active) VALUES
		('dvir_tpl_demo',$1,'Pre-trip standard','["Lights","Tires","Brakes","Mirrors","Horn","Fluid levels"]'::jsonb,true)
		ON CONFLICT (id) DO NOTHING`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO dvir_submissions (id, tenant_id, vehicle_id, driver_id, template_id, status, notes, blocks_dispatch, submitted_at) VALUES
		('seed_dvir_ok',$1,$2,$3,'dvir_tpl_demo','passed','Pre-trip clear',false,$4),
		('seed_dvir_oos',$1,$5,$6,'dvir_tpl_demo','failed','Brake issue — OOS',true,$7)`,
		tenant, veh1, drvYoussef, now.Add(-90*time.Minute),
		veh6, drvKarim, now.Add(-3*time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO dvir_defects (id, tenant_id, submission_id, item, severity, notes) VALUES
		('seed_dvir_def_1',$1,'seed_dvir_oos','Brakes','out_of_service','Soft pedal')`,
		tenant); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE work_orders SET blocks_dispatch=false, odometer_due=45000, meter_interval_km=10000
		WHERE id='seed_wo_1' AND tenant_id=$1`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO notifications (id, tenant_id, user_id, title, body, source_type, source_id, read_at, created_at) VALUES
		('seed_ntf_1',$1,'user_dispatcher','Late stop','JOB-1004 delivery window passed','job.late','seed_jstop_4a',NULL,$2),
		('seed_ntf_2',$1,'user_driver','New assignment','JOB-1001 assigned to you','job.assigned',$3,NULL,$2)`,
		tenant, now.Add(-5*time.Minute), jobAssigned); err != nil {
		return err
	}

	return nil
}

func seedCount() int {
	n := 50
	if v := strings.TrimSpace(os.Getenv("OSTOUL_SEED_COUNT")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			n = parsed
		}
	}
	if n < 8 {
		n = 8 // curated demo vehicles are always included
	}
	return n
}

// seedDriverName returns a realistic Moroccan full name for generated drivers.
// Indices 1–6 are curated in SQL; this is used from index 7 upward.
func seedDriverName(i int) string {
	first := []string{
		"Hassan", "Amina", "Mehdi", "Nadia", "Said", "Laila", "Hamza", "Imane",
		"Adil", "Sara", "Amine", "Khadija", "Bilal", "Nour", "Reda", "Hiba",
		"Anas", "Soukaina", "Younes", "Meriem", "Ismail", "Ghita", "Othmane", "Zineb",
		"Tarik", "Asmae", "Walid", "Ibtissam", "Nabil", "Sanaa", "Jalal", "Rim",
		"Samir", "Wiam", "Hicham", "Dounia", "Ayoub", "Salma", "Badr", "Ilham",
		"Fouad", "Meryem", "Khalid", "Naima", "Yassine", "Hajar", "Abdelali", "Siham",
	}
	last := []string{
		"Alaoui", "Idrissi", "Chraibi", "Kadiri", "Benjelloun", "Ouazzani", "Squalli", "Filali",
		"Berrada", "Amrani", "Lahlou", "Sennaoui", "Tahiri", "Bouziane", "Kettani", "Naciri",
		"Sebti", "Hakimi", "Ziani", "Mokhtari", "Bennouna", "Cherkaoui", "Lamrani", "Fassi",
		"Tazi", "Mansouri", "El Amrani", "Bennani", "El Fassi", "Benali", "Ouahbi", "Sefrioui",
	}
	// Offset so index 7 does not collide with curated first-six naming style.
	idx := i - 7
	if idx < 0 {
		idx = 0
	}
	return first[idx%len(first)] + " " + last[(idx/len(first))%len(last)]
}

// applyLoadStatuses keeps curated demo variety on the first 8 vehicles, then
// fills remaining slots so the fleet has ~parkedTarget parked and
// ~maintTarget maintenance; everything else stays moving for load tests.
func applyLoadStatuses(vehicles []seedVeh, parkedTarget, maintTarget int) {
	if len(vehicles) == 0 {
		return
	}
	parkedNeed, maintNeed := parkedTarget, maintTarget
	for i := range vehicles {
		switch vehicles[i].status {
		case "parked":
			parkedNeed--
		case "maintenance":
			maintNeed--
		}
	}
	// Prefer converting generated (index >= 8) moving vehicles.
	for i := len(vehicles) - 1; i >= 0 && (parkedNeed > 0 || maintNeed > 0); i-- {
		if i < 8 {
			continue // leave curated statuses alone
		}
		if vehicles[i].status != "moving" {
			continue
		}
		if parkedNeed > 0 {
			vehicles[i].status = "parked"
			vehicles[i].speed = 0
			parkedNeed--
			continue
		}
		if maintNeed > 0 {
			vehicles[i].status = "maintenance"
			vehicles[i].speed = 0
			maintNeed--
		}
	}
}

func seedPresenceMotion(status string) (presence, motion, override string) {
	switch status {
	case "moving":
		return "online", "moving", ""
	case "idling":
		return "online", "idling", ""
	case "parked":
		return "online", "parked", ""
	case "offline":
		return "offline", "parked", ""
	case "maintenance":
		return "offline", "parked", "maintenance"
	case "critical":
		return "online", "moving", "critical"
	default:
		return "offline", "parked", ""
	}
}

// cityFromLatLng maps seed coordinates to demo city labels.
func cityFromLatLng(lat, lng float64) string {
	type ref struct {
		name     string
		lat, lng float64
	}
	refs := []ref{
		{"Casablanca", 33.57, -7.59},
		{"Rabat", 34.02, -6.84},
		{"Tangier", 35.76, -5.83},
		{"Marrakech", 31.63, -7.98},
		{"Agadir", 30.43, -9.60},
	}
	best := refs[0].name
	bestD := 1e18
	for _, r := range refs {
		dlat, dlng := lat-r.lat, lng-r.lng
		d := dlat*dlat + dlng*dlng
		if d < bestD {
			bestD = d
			best = r.name
		}
	}
	return best
}

func insertTripBreadcrumbs(
	exec func(string, ...any) error,
	tenant, tripID, vehicleID, deviceID string,
	baseSpeed float64,
	from, to time.Time,
	n int,
	path [][2]float64,
	syncLivePos bool,
) error {
	if n < 2 {
		n = 2
	}
	if len(path) < 2 {
		return nil
	}
	span := to.Sub(from)
	if span <= 0 {
		span = time.Hour
	}
	var endLat, endLng float64
	var endCity string
	var endFuel float64
	for i := 0; i < n; i++ {
		frac := float64(i) / float64(n-1)
		seg := frac * float64(len(path)-1)
		si := int(seg)
		if si >= len(path)-1 {
			si = len(path) - 2
		}
		local := seg - float64(si)
		lat := path[si][0] + (path[si+1][0]-path[si][0])*local
		lng := path[si][1] + (path[si+1][1]-path[si][1])*local
		endLat, endLng = lat, lng
		at := from.Add(time.Duration(float64(span) * frac))
		speed := baseSpeed
		if speed <= 0 {
			speed = 55
		}
		city := cityFromLatLng(lat, lng)
		fuel := 70.0 - float64(i)*1.5
		endCity, endFuel = city, fuel
		attrs, err := json.Marshal(map[string]any{"city": city, "fuel": fuel, "odometer": 50000 + float64(i)*12})
		if err != nil {
			return err
		}
		ignition := true
		if err := exec(`
			INSERT INTO positions (id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m, ignition, recorded_at, received_at, attributes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,90,40,$8,$9,$9,$10::jsonb)`,
			"seed_bc_"+tripID+"_"+itoa(i), tenant, deviceID, vehicleID, lat, lng, speed, ignition, at, string(attrs)); err != nil {
			return err
		}
	}
	if syncLivePos {
		attrs, err := json.Marshal(map[string]any{"city": endCity, "fuel": endFuel, "odometer": 50000 + float64(n-1)*12})
		if err != nil {
			return err
		}
		speed := baseSpeed
		if speed <= 0 {
			speed = 55
		}
		if err := exec(`
			UPDATE positions SET lat=$3, lng=$4, speed_kmh=$5, recorded_at=$6, received_at=$6, attributes=$7::jsonb, ignition=true
			WHERE id=$1 AND tenant_id=$2`,
			"seed_pos_"+vehicleID, tenant, endLat, endLng, speed, to, string(attrs)); err != nil {
			return err
		}
	}
	return nil
}

func pathDistanceKm(path [][2]float64) float64 {
	var sum float64
	for i := 1; i < len(path); i++ {
		sum += geo.HaversineKm(path[i-1][0], path[i-1][1], path[i][0], path[i][1])
	}
	return sum
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// syncTraccarDevices registers seed devices in Traccar via the same DeviceService
// EnsureMapping path used by POST /devices (Provision). No-op when the API token is unset.
func syncTraccarDevices(ctx context.Context, pool *pgxpool.Pool, cfg config.Config) (int, error) {
	token, err := traccar.ResolveAPIToken(ctx, cfg.Traccar.BaseURL, cfg.Traccar.APIToken, cfg.Traccar.Email, cfg.Traccar.Password, cfg.Env)
	if err != nil {
		// No credentials configured — seed still works; simulate will fail loudly later.
		if cfg.Traccar.APIToken == "" && cfg.Traccar.Email == "" && cfg.Traccar.Password == "" {
			return 0, nil
		}
		return 0, err
	}
	cfg.Traccar.APIToken = token
	mapper := &devicespg.Mapper{Pool: pool}
	httpClient := traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
	svc := &devicespg.DeviceService{
		Repo:     &devicespg.DeviceRepo{Pool: pool},
		Mapper:   mapper,
		Commands: &traccar.DeviceCommands{Mapper: mapper, Client: httpClient, Devices: httpClient},
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.tenant_id
		FROM devices d
		WHERE d.id LIKE 'seed_%'
		ORDER BY d.id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type item struct{ id, tenant string }
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.tenant); err != nil {
			return 0, err
		}
		list = append(list, it)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	workers := 8
	if v := strings.TrimSpace(os.Getenv("OSTOUL_SEED_SYNC_WORKERS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			workers = n
		}
	}
	if workers > len(list) {
		workers = len(list)
	}
	if workers < 1 {
		return 0, nil
	}

	jobs := make(chan item, len(list))
	var synced atomic.Int64
	var once sync.Once
	var firstErr error
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				if _, err := svc.EnsureMapping(ctx, it.tenant, it.id); err != nil {
					once.Do(func() { firstErr = fmt.Errorf("ensure %s: %w", it.id, err) })
					continue
				}
				synced.Add(1)
			}
		}()
	}
	for _, it := range list {
		jobs <- it
	}
	close(jobs)
	wg.Wait()
	return int(synced.Load()), firstErr
}
