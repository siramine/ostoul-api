package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/traccar"
	"github.com/ostoul/ostoul-api/pkg/geo"
)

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
	defer tx.Rollback(ctx)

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
		fmt.Printf("  traccar: synced %d device mappings via API\n", synced)
	}

	fmt.Println("seed complete:")
	fmt.Println("  tenant: org_atlas")
	fmt.Println("  fleet/vehicles/devices/positions/trips/alerts/geofences linked")
	fmt.Println("  catalog domains seeded with matching plates, drivers, sites, models")
	fmt.Println("  login: dispatcher@atlas-transport.ma / password")
}

// clearSeedData removes prior demo rows (seed_* and traccar: positions) in
// child→parent order so re-seeding is idempotent.
func clearSeedData(ctx context.Context, tx pgx.Tx) error {
	queries := []string{
		`DELETE FROM positions WHERE id LIKE 'seed_%' OR id LIKE 'traccar:%'`,
		`DELETE FROM webhook_deliveries WHERE id LIKE 'seed_%' OR webhook_id LIKE 'seed_%'`,
		`DELETE FROM alerts WHERE id LIKE 'seed_%'`,
		`DELETE FROM trips WHERE id LIKE 'seed_%'`,
		`DELETE FROM geofence_events WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicle_geofence_state WHERE geofence_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM geofences WHERE id LIKE 'seed_%'`,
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
		`DELETE FROM org_users WHERE id LIKE 'seed_%' OR id = 'user_dispatcher'`,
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

	// --- org catalog (linked to auth users via user_id) ---
	if err := mustExec(`
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active) VALUES
		('user_dispatcher',$1,'user_dispatcher','Amine Kaabouch','dispatcher@atlas-transport.ma','Dispatcher','active',true,'now'),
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

	// --- drivers (plates match vehicles below) ---
	if err := mustExec(`
		INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip) VALUES
		($2,$1,'Youssef El Amrani','on-duty',$8,'+212661204418','valid',92,'2h ago'),
		($3,$1,'Salma Bennani','on-duty',$9,'+212662881190','valid',88,'45m ago'),
		($4,$1,'Karim Tazi','off-duty',$10,'+212670441221','expiring',74,'1d ago'),
		($5,$1,'Omar El Fassi','on-duty',$11,'+212661998877','valid',81,'3h ago'),
		($6,$1,'Rachid Mansouri','on-duty',$8,'+212661555010','valid',85,'2h ago'),
		($7,$1,'F.Z. Benali','rest',$9,'+212662555020','valid',90,'45m ago')
	`, tenant, drvYoussef, drvSalma, drvKarim, drvOmar, drvRachid, drvFZ,
		plate[veh1], plate[veh2], plate[veh3], plate[veh8]); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO fleets (id, tenant_id, name, region) VALUES
		($1,$2,$3,$4),
		($5,$2,$6,$7)`,
		fleetID, tenant, "Casablanca Metro", "MA-CAS",
		fleetNorthID, "North Corridor", "MA-TNG"); err != nil {
		return err
	}

	type veh struct {
		id, plate, model, status, deviceID, serial, imei, traccarID, driverID, fleetID string
		lat, lng, speed                                                               float64
	}
	vehicles := []veh{
		{veh1, plate[veh1], "Renault Master", "moving", dev1, "OST-8821", "356938035643801", "1001", drvYoussef, fleetID, 33.5731, -7.5898, 68},
		{veh2, plate[veh2], "Iveco Daily", "moving", dev2, "OST-7710", "356938035643802", "1002", drvSalma, fleetID, 33.9716, -6.8498, 82},
		{veh3, plate[veh3], "Mercedes Actros", "idling", dev3, "OST-9002", "356938035643803", "1003", drvKarim, fleetNorthID, 35.7595, -5.8340, 0},
		{veh4, plate[veh4], "Ford Transit", "parked", dev4, "OST-4412", "356938035643804", "1004", "", fleetID, 34.0209, -6.8416, 0},
		{veh5, plate[veh5], "Scania R450", "offline", dev5, "OST-5501", "356938035643805", "1005", "", fleetNorthID, 31.6295, -7.9811, 0},
		{veh6, plate[veh6], "Volvo FH", "maintenance", dev6, "OST-6608", "356938035643806", "1006", "", fleetID, 33.5950, -7.6180, 0},
		{veh7, plate[veh7], "Peugeot Partner", "critical", dev7, "OST-7703", "356938035643807", "1007", "", fleetID, 33.5880, -7.6110, 12},
		{veh8, plate[veh8], "MAN TGX", "moving", dev8, "OST-8809", "356938035643808", "1008", drvOmar, fleetNorthID, 30.4278, -9.5981, 74},
	}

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
		// Critical vehicle uses older T200; others on T400 stable.
		model, firmware := modelT400, fwT400Stable
		if v.id == veh7 {
			model, firmware = modelT200, fwT200
		}
		if err := mustExec(`
			INSERT INTO devices (id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			v.deviceID, tenant, v.imei, v.serial, model, v.id, state, firmware, now); err != nil {
			return err
		}
		if err := mustExec(`
			INSERT INTO device_mappings (ostoul_device_id, traccar_device_id, tenant_id)
			VALUES ($1,$2,$3)`, v.deviceID, v.traccarID, tenant); err != nil {
			return err
		}
		ignition := v.status == "moving" || v.status == "idling" || v.status == "critical"
		city := cityFromLatLng(v.lat, v.lng)
		fuel := 35.0 + float64(i%6)*10 // 35–85
		odo := 40000.0 + float64(i)*17500 // 40000–162500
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
		tripID       string
		v            veh
		from, to     time.Time
		n            int
		path         [][2]float64
		syncLivePos  bool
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
		('seed_pair_2',$1,'Salma Bennani','F.Z. Benali',$3,'2026-06-01','2026-12-31','scheduled')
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

	// OTA targets match device model counts (7× T400, 1× T200).
	if err := mustExec(`
		INSERT INTO ota_campaigns (id, tenant_id, name, model, firmware, targets, progress, success, failed, status, created_by) VALUES
		('seed_ota_1',$1,'July T400 rollout',$2,$3,7,55,3,1,'running','Amine Kaabouch'),
		('seed_ota_2',$1,'T200 baseline',$4,$5,1,100,1,0,'completed','System')
	`, tenant, modelT400, fwT400Staged, modelT200, fwT200); err != nil {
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
		('seed_ff_2',$1,'ota-auto-retry','prod',false,25,'devices','2026-07-20')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO gdpr_requests (id, tenant_id, type, subject, status, requested, due) VALUES
		('seed_gdpr_1',$1,'export','driver:seed_drv_1','processing','2026-07-20','2026-07-27'),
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

	return nil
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

// syncTraccarDevices registers seed devices in Traccar (by IMEI) and rewrites device_mappings
// to the real numeric Traccar IDs. No-op when OSTOUL_TRACCAR_API_TOKEN is unset.
func syncTraccarDevices(ctx context.Context, pool *pgxpool.Pool, cfg config.Config) (int, error) {
	if cfg.Traccar.APIToken == "" {
		return 0, nil
	}
	client := traccar.NewHTTPDeviceClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.imei, d.serial, d.tenant_id
		FROM devices d
		WHERE d.id LIKE 'seed_%'
		ORDER BY d.id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type row struct {
		id, imei, serial, tenant string
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.imei, &r.serial, &r.tenant); err != nil {
			return 0, err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	synced := 0
	for _, r := range list {
		uniqueID := r.imei
		if uniqueID == "" {
			uniqueID = r.serial
		}
		traccarID, err := client.EnsureDevice(ctx, uniqueID, r.serial)
		if err != nil {
			return synced, fmt.Errorf("ensure %s: %w", r.id, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO device_mappings (ostoul_device_id, traccar_device_id, tenant_id)
			VALUES ($1,$2,$3)
			ON CONFLICT (ostoul_device_id) DO UPDATE
			SET traccar_device_id=EXCLUDED.traccar_device_id, tenant_id=EXCLUDED.tenant_id`,
			r.id, traccarID, r.tenant); err != nil {
			return synced, err
		}
		synced++
	}
	return synced, nil
}

