package simfixture

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/waste"
)

const (
	TenantID = bootstrap.DevTenantID
	passHash = bootstrap.DevPasswordHash
)

// SeedWorld inserts Atlas world fixtures only (no in-progress jobs/runs/excursions).
// Operational day state is earned later via HTTP + Traccar telemetry (simday).
func SeedWorld(ctx context.Context, tx pgx.Tx) error {
	const tenant = TenantID
	now := time.Now().UTC()

	if err := bootstrap.EnsureDevSeedLogins(ctx, tx); err != nil {
		return fmt.Errorf("dev seed logins: %w", err)
	}

	must := func(sql string, args ...any) error {
		_, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			snippet := sql
			if len(snippet) > 120 {
				snippet = snippet[:120] + "…"
			}
			return fmt.Errorf("%s: %w", strings.TrimSpace(snippet), err)
		}
		return nil
	}

	const (
		fleetID, fleetNorthID = "seed_flt_casa", "seed_flt_north"
		brCasa, brNorth       = "seed_br_casa", "seed_br_north"
		roleFleetOps          = "seed_role_fleet_ops"
		clsVan, clsReefer, clsHeavy = "seed_cls_1", "seed_cls_2", "seed_cls_3"
		grpCasa, grpCoastal, grpNorth = "seed_grp_1", "seed_grp_2", "seed_grp_3"
		siteCasa, siteTangier, siteRabat = "seed_site_1", "seed_site_2", "seed_site_3"
		siteKenitra, siteMarrakech, siteAgadir, siteSidiM = "seed_site_4", "seed_site_5", "seed_site_6", "seed_site_7"
		drv1, drv2, drv3, drv4, drv5, drv6 = "seed_drv_1", "seed_drv_2", "seed_drv_3", "seed_drv_4", "seed_drv_5", "seed_drv_6"
		veh1, veh2, veh3, veh4 = "seed_veh_1", "seed_veh_2", "seed_veh_3", "seed_veh_4"
		veh5, veh6, veh7, veh8 = "seed_veh_5", "seed_veh_6", "seed_veh_7", "seed_veh_8"
		gfCasa, gfPort, gfYard = "seed_gf_1", "seed_gf_2", "seed_gf_3"
		modelPrimary, fwPrimary = "FMC130", "03.28.07.Rev.00"
	)

	plate := map[string]string{
		veh1: "45219-A-6", veh2: "22841-B-1", veh3: "51120-C-16", veh4: "33450-D-6",
		veh5: "88710-A-7", veh6: "10234-B-6", veh7: "66102-C-1", veh8: "19002-A-16",
	}

	if err := must(`
		INSERT INTO custom_roles (id, tenant_id, name, description, permissions, created_at, updated_at) VALUES
		($2,$1,'Fleet Ops','Branch fleet manager',
		 ARRAY['vehicles.read','vehicles.write','drivers.read','drivers.write','jobs.read','jobs.write',
		       'work_orders.read','work_orders.write','catalog.write'],$3,$3)`,
		tenant, roleFleetOps, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO users (id, email, name, password_hash, status, email_verified_at) VALUES
		('user_ops','ops@atlas-transport.ma','Sara Idrissi',$1,'active',$2)
		ON CONFLICT (id) DO UPDATE SET email=EXCLUDED.email, name=EXCLUDED.name,
			password_hash=EXCLUDED.password_hash, status='active',
			email_verified_at=COALESCE(users.email_verified_at, EXCLUDED.email_verified_at)`,
		passHash, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES ($1,'user_ops',$2)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		tenant, roleFleetOps); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active) VALUES
		('user_ops',$1,'user_ops','Sara Idrissi','ops@atlas-transport.ma','Fleet Ops','active',true,'1h ago')
		ON CONFLICT (id) DO UPDATE SET user_id=EXCLUDED.user_id, name=EXCLUDED.name, email=EXCLUDED.email, role=EXCLUDED.role`,
		tenant); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO branches (id, tenant_id, name, code, address, city, contact, notes, lat, lng, created_at, updated_at) VALUES
		($2,$1,'Casablanca Metro','CAS','Bd Zerktouni, Ain Sebaa','Casablanca','+212522000111','HQ',$5,$6,$3,$3),
		($4,$1,'North Corridor','TNG','Port Tanger Med complex','Tangier','+212539000222','North',$7,$8,$3,$3)`,
		tenant, brCasa, now, brNorth,
		PlaceCasaDC[0], PlaceCasaDC[1], PlaceTangierMed[0], PlaceTangierMed[1]); err != nil {
		return err
	}

	casaX, casaY := latLngToMapXY(PlaceCasaDC[0], PlaceCasaDC[1])
	tngX, tngY := latLngToMapXY(PlaceTangierMed[0], PlaceTangierMed[1])
	rbaX, rbaY := latLngToMapXY(PlaceRabatAgdal[0], PlaceRabatAgdal[1])
	kenX, kenY := latLngToMapXY(PlaceKenitra[0], PlaceKenitra[1])
	marX, marY := latLngToMapXY(PlaceMarrakech[0], PlaceMarrakech[1])
	agaX, agaY := latLngToMapXY(PlaceAgadir[0], PlaceAgadir[1])
	sidX, sidY := latLngToMapXY(PlaceSidiMaarouf[0], PlaceSidiMaarouf[1])

	if err := must(`
		INSERT INTO sites (id, tenant_id, name, type, address, city, contact, vehicles_present, hours, x, y, branch_id) VALUES
		($2,$1,'Casablanca DC','depot','Bd Zerktouni','Casablanca','+212522000111',3,'24/7',$8,$9,$16),
		($3,$1,'Tangier Med','port','Port Tanger Med','Tangier','+212539000222',1,'06:00–22:00',$10,$11,$17),
		($4,$1,'Rabat Hub','hub','Av. Hassan II','Rabat','+212537000333',2,'07:00–19:00',$12,$13,$16),
		($5,$1,'Kenitra Staging','depot','Zone industrielle','Kenitra','+212537000444',0,'06:00–20:00',$14,$15,$17),
		($6,$1,'Marrakech Depot','depot','Route de Casablanca','Marrakech','+212524000555',1,'07:00–19:00',$18,$19,$16),
		($7,$1,'Agadir Yard','yard','Zone portuaire Anza','Agadir','+212528000666',1,'06:00–22:00',$20,$21,$16),
		($22,$1,'Sidi Maarouf Hub','hub','Sidi Maarouf','Casablanca','+212522000777',0,'07:00–21:00',$23,$24,$16)`,
		tenant, siteCasa, siteTangier, siteRabat, siteKenitra, siteMarrakech, siteAgadir,
		casaX, casaY, tngX, tngY, rbaX, rbaY, kenX, kenY,
		brCasa, brNorth, marX, marY, agaX, agaY, siteSidiM, sidX, sidY); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO vehicle_classes (id, tenant_id, name, capacity, fuel_type, marker_color, vehicle_count) VALUES
		($2,$1,'Cargo Van','1.2 t','Diesel','#2f9e44',3),
		($3,$1,'Refrigerated','3.5 t','Diesel','#1971c2',2),
		($4,$1,'Heavy Truck','18 t','Diesel','#e03131',3)`,
		tenant, clsVan, clsReefer, clsHeavy); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO vehicle_groups (id, tenant_id, name, parent, manager, vehicle_count, region) VALUES
		($2,$1,'Casablanca Metro','','Amine Kaabouch',4,'MA-CAS'),
		($3,$1,'Coastal Distribution',$2,'Salma Bennani',2,'MA-RBA'),
		($4,$1,'North Corridor','','Karim Tazi',2,'MA-TNG')`,
		tenant, grpCasa, grpCoastal, grpNorth); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO device_models (
			id, tenant_id, name, manufacturer, protocol, decoder, capabilities, firmware_compat,
			cap_can, cap_fuel_probe, cap_camera, cap_temp, cap_io, cap_backup_battery,
			certifications, protocol_notes, compatibility_rules
		) VALUES
		('seed_dm_fmc130',$1,'FMC130','Teltonika','teltonika','codec8','ignition,gps,can,io,4g,temp','03.28.x',
			TRUE, FALSE, FALSE, TRUE, TRUE, TRUE, 'CE, E-mark', 'Atlas primary fleet SKU',
			'{"traccarProtocol":"teltonika","traccarPort":5027}'::jsonb),
		('seed_dm_osmand',$1,'Traccar Client','Traccar','osmand','http','gps','',
			FALSE, FALSE, FALSE, FALSE, FALSE, FALSE, '', 'OsmAnd HTTP (port 5055)',
			'{"traccarProtocol":"osmand","traccarPort":5055}'::jsonb)`,
		tenant); err != nil {
		return err
	}
	if err := must(`UPDATE device_models SET cap_immobilize=TRUE WHERE tenant_id=$1 AND name='FMC130'`, tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO firmware_releases (id, tenant_id, version, model, rollout, size, released, notes) VALUES
		('seed_fw_1',$1,$2,$3,'stable','4.2 MB','2026-06-01','FMC130 baseline')`,
		tenant, fwPrimary, modelPrimary); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip, branch_id,
			employee_id, employment_status, email, license_class, license_number, license_expiry, hire_date) VALUES
		($2,$1,'Youssef El Amrani','on-duty',$8,'+212661204418','valid',92,'—',$12,
			'EMP-1001','active','youssef.elamrani@atlas-transport.ma','C','MA-C-204418','2027-05-15','2019-03-01'),
		($3,$1,'Salma Bennani','on-duty',$9,'+212662881190','valid',88,'—',$12,
			'EMP-1002','active','salma.bennani@atlas-transport.ma','B','MA-B-881190','2028-01-20','2020-06-15'),
		($4,$1,'Karim Tazi','off-duty',$10,'+212670441221','expiring',74,'—',$13,
			'EMP-1003','active','karim.tazi@atlas-transport.ma','C','MA-C-441221','2026-09-01','2018-11-10'),
		($5,$1,'Omar El Fassi','on-duty',$11,'+212661998877','valid',81,'—',$12,
			'EMP-1004','active','omar.elfassi@atlas-transport.ma','C','MA-C-998877','2027-11-30','2021-02-01'),
		($6,$1,'Rachid Mansouri','on-duty',$8,'+212661555010','valid',85,'—',$12,
			'EMP-1005','on_leave','rachid.mansouri@atlas-transport.ma','B','MA-B-555010','2027-08-12','2017-09-01'),
		($7,$1,'Fatima Zahra Benali','rest',$9,'+212662555020','valid',90,'—',$12,
			'EMP-1006','active','fz.benali@atlas-transport.ma','B','MA-B-555020','2028-04-05','2022-01-15')`,
		tenant, drv1, drv2, drv3, drv4, drv5, drv6,
		plate[veh1], plate[veh2], plate[veh3], plate[veh8], brCasa, brNorth); err != nil {
		return err
	}

	vehicleCount := SeedCount()
	for i := 7; i <= vehicleCount; i++ {
		if err := must(`
			INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip, branch_id)
			VALUES ($1,$2,$3,'on-duty','',$4,'valid',$5,'—',$6)`,
			fmt.Sprintf("seed_drv_%d", i), tenant, fmt.Sprintf("Driver %d", i),
			fmt.Sprintf("+2126%08d", 10000000+i), 70+(i%25), brCasa); err != nil {
			return err
		}
	}

	if err := must(`
		INSERT INTO fleets (id, tenant_id, name, region) VALUES
		($1,$2,'Casablanca Metro','MA-CAS'), ($3,$2,'North Corridor','MA-TNG')`,
		fleetID, tenant, fleetNorthID); err != nil {
		return err
	}

	type veh struct {
		id, plate, model, status, deviceID, serial, imei, driverID, fleetID string
		lat, lng, speed float64
	}
	vehicles := []veh{
		{veh1, plate[veh1], "Renault Master", "parked", "seed_dev_1", "OST-8821", "356938035643801", drv1, fleetID, PlaceCasaCentre[0], PlaceCasaCentre[1], 0},
		{veh2, plate[veh2], "Iveco Daily", "parked", "seed_dev_2", "OST-7710", "356938035643802", drv2, fleetID, PlaceRabatAgdal[0], PlaceRabatAgdal[1], 0},
		{veh3, plate[veh3], "Mercedes Actros", "parked", "seed_dev_3", "OST-9002", "356938035643803", drv3, fleetNorthID, PlaceTangierMed[0] - 0.01, PlaceTangierMed[1] - 0.02, 0},
		{veh4, plate[veh4], "Ford Transit", "parked", "seed_dev_4", "OST-4412", "356938035643804", "seed_drv_7", fleetID, PlaceRabatCentre[0], PlaceRabatCentre[1], 0},
		{veh5, plate[veh5], "Scania R450", "parked", "seed_dev_5", "OST-5501", "356938035643805", "seed_drv_8", fleetID, PlaceMarrakech[0], PlaceMarrakech[1], 0},
		{veh6, plate[veh6], "Volvo FH", "maintenance", "seed_dev_6", "OST-6608", "356938035643806", drv5, fleetID, PlaceCasaDC[0], PlaceCasaDC[1], 0},
		{veh7, plate[veh7], "Peugeot Partner", "parked", "seed_dev_7", "OST-7703", "356938035643807", drv6, fleetID, PlaceCasaDC[0] + 0.008, PlaceCasaDC[1] + 0.01, 0},
		{veh8, plate[veh8], "MAN TGX", "parked", "seed_dev_8", "OST-8809", "356938035643808", drv4, fleetID, PlaceAgadir[0], PlaceAgadir[1], 0},
	}
	for n := len(vehicles) + 1; n <= vehicleCount; n++ {
		hub := [][2]float64{PlaceCasaCentre, PlaceRabatAgdal, PlaceKenitra, PlaceMarrakech}[(n-1)%4]
		vehicles = append(vehicles, veh{
			id: fmt.Sprintf("seed_veh_%d", n), plate: fmt.Sprintf("%05d-A-6", 20000+n),
			model: "Isuzu NPR", status: "parked", deviceID: fmt.Sprintf("seed_dev_%d", n),
			serial: fmt.Sprintf("OST-%04d", 9000+n), imei: fmt.Sprintf("%015d", 356938035643800+n),
			driverID: fmt.Sprintf("seed_drv_%d", n), fleetID: fleetID,
			lat: hub[0], lng: hub[1],
		})
	}
	for _, v := range vehicles {
		if v.driverID != "" {
			_ = must(`UPDATE drivers SET vehicle_plate=$3 WHERE id=$1 AND tenant_id=$2`, v.driverID, tenant, v.plate)
		}
	}

	for i, v := range vehicles {
		branchID := brCasa
		if v.fleetID == fleetNorthID {
			branchID = brNorth
		}
		if err := must(`
			INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, branch_id, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			v.id, tenant, v.fleetID, v.plate, v.model, v.status, v.deviceID, v.driverID, branchID, now); err != nil {
			return err
		}
		state := "online"
		if v.status == "maintenance" {
			state = "delayed"
		}
		if err := must(`
			INSERT INTO devices (id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			v.deviceID, tenant, v.imei, v.serial, modelPrimary, v.id, state, fwPrimary, now); err != nil {
			return err
		}
		if err := must(`
			INSERT INTO device_assignments (id, tenant_id, device_id, vehicle_id, assigned_at, actor_id, reason)
			VALUES ($1,$2,$3,$4,$5,'system','seed')`,
			"asg_"+v.deviceID, tenant, v.deviceID, v.id, now); err != nil {
			return err
		}
		var tempC, humidity *float64
		var doorOpen *bool
		if v.id == veh2 {
			t, h := 4.0, 62.0
			d := false
			tempC, humidity, doorOpen = &t, &h, &d
		} else if v.id == veh8 {
			t, h := -17.5, 38.0
			d := false
			tempC, humidity, doorOpen = &t, &h, &d
		}
		var engineHours any
		var engineHoursAt any
		if v.id == veh3 || v.id == veh5 || v.id == veh6 || v.id == veh8 {
			engineHours = 8200 + float64(i)*37.5
			engineHoursAt = now
		}
		if err := must(`
			INSERT INTO vehicle_current_state (
				vehicle_id, tenant_id, presence, motion, lat, lng, speed_kmh, ignition, heading,
				last_event_at, last_position_at, override_status, updated_at,
				fuel_level_pct, fuel_level_updated_at,
				temp_c, temp_updated_at, humidity_pct, humidity_updated_at, door_open, door_open_updated_at,
				engine_hours, engine_hours_updated_at
			) VALUES (
				$1,$2,'online','stopped',$3,$4,0,false,90,$5,$5,'',$5,
				$6,$5,
				$7,$8,$9,$10,$11,$12,
				$13,$14
			)`,
			v.id, tenant, v.lat, v.lng, now, 50.0+float64(i%4)*10,
			tempC, nullableTime(tempC != nil, now), humidity, nullableTime(humidity != nil, now),
			doorOpen, nullableTime(doorOpen != nil, now),
			engineHours, engineHoursAt,
		); err != nil {
			return err
		}
	}

	// Depot + stop geofences (waste / dispatch destinations).
	if err := must(`
		INSERT INTO geofences (id, tenant_id, name, shape, active, center_lat, center_lng, radius_m, ring) VALUES
		($2,$1,'Casablanca DC','circle',true,$5,$6,1500,'[]'::jsonb),
		($3,$1,'Port Tanger Med','circle',true,$7,$8,2000,'[]'::jsonb),
		($4,$1,'Casa Yard','polygon',true,$9,$10,NULL,
		 '[{"lat":33.582,"lng":-7.640},{"lat":33.582,"lng":-7.625},{"lat":33.596,"lng":-7.625},{"lat":33.596,"lng":-7.640}]'::jsonb),
		('seed_gf_stop_calif',$1,'Californie Stop','circle',true,$11,$12,80,'[]'::jsonb),
		('seed_gf_stop_sidi',$1,'Sidi Maarouf Stop','circle',true,$13,$14,80,'[]'::jsonb),
		('seed_gf_stop_rabat',$1,'Rabat Agdal Stop','circle',true,$15,$16,100,'[]'::jsonb),
		('seed_gf_stop_waste_1',$1,'Waste Ain Sebaa','circle',true,$17,$18,60,'[]'::jsonb),
		('seed_gf_stop_waste_2',$1,'Waste Maarif','circle',true,$19,$20,60,'[]'::jsonb),
		('seed_gf_stop_waste_3',$1,'Waste Anfa','circle',true,$21,$22,60,'[]'::jsonb)`,
		tenant, gfCasa, gfPort, gfYard,
		PlaceCasaDC[0], PlaceCasaDC[1], PlaceTangierMed[0], PlaceTangierMed[1],
		PlaceCasaDC[0], PlaceCasaDC[1],
		PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1],
		PlaceSidiMaarouf[0], PlaceSidiMaarouf[1],
		PlaceRabatAgdal[0], PlaceRabatAgdal[1],
		PlaceCasaDC[0]+0.008, PlaceCasaDC[1]-0.006,
		PlaceCasaCentre[0]-0.01, PlaceCasaCentre[1]-0.01,
		PlaceAnfa[0], PlaceAnfa[1],
	); err != nil {
		return err
	}

	// Enabled alert rules so workers fire during simday.
	if err := must(`DELETE FROM alert_rules WHERE id = 'rule_overspeed'`); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO alert_rules (id, tenant_id, name, rule_type, threshold, active) VALUES
		('seed_rule_overspeed',$1,'Overspeed','overspeed',90,true),
		('seed_rule_idle_timeout',$1,'Idle timeout','idle_timeout',15,true),
		('seed_rule_offline',$1,'Device offline','offline',0,true),
		('seed_rule_geofence_enter',$1,'Geofence enter','geofence_enter',0,true),
		('seed_rule_geofence_exit',$1,'Geofence exit','geofence_exit',0,true),
		('seed_rule_fuel_sudden_drop',$1,'Fuel sudden drop','fuel_sudden_drop',15,true)`,
		tenant); err != nil {
		return err
	}

	// Driver logins (Youssef + Salma).
	if err := must(`
		INSERT INTO users (id, email, name, password_hash, status, driver_id, email_verified_at) VALUES
		('user_driver','driver@atlas-transport.ma','Youssef El Amrani',$1,'active',$2,$4),
		('user_driver_2','driver2@atlas-transport.ma','Salma Bennani',$1,'active',$3,$4)
		ON CONFLICT (id) DO UPDATE SET email=EXCLUDED.email, name=EXCLUDED.name,
			password_hash=EXCLUDED.password_hash, status='active', driver_id=EXCLUDED.driver_id,
			email_verified_at=COALESCE(users.email_verified_at, EXCLUDED.email_verified_at)`,
		passHash, drv1, drv2, now); err != nil {
		return err
	}
	for _, uid := range []string{"user_driver", "user_driver_2"} {
		if err := must(`
			INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES ($1,$2,'Driver')
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`, tenant, uid); err != nil {
			return err
		}
	}
	if err := must(`
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active) VALUES
		('user_driver',$1,'user_driver','Youssef El Amrani','driver@atlas-transport.ma','Driver','active',false,'now'),
		('user_driver_2',$1,'user_driver_2','Salma Bennani','driver2@atlas-transport.ma','Driver','active',false,'now')
		ON CONFLICT (id) DO UPDATE SET user_id=EXCLUDED.user_id, name=EXCLUDED.name, email=EXCLUDED.email, role=EXCLUDED.role`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO branch_members (tenant_id, branch_id, user_id, created_at) VALUES
		($1,$2,'user_dispatcher',$4), ($1,$3,'user_dispatcher',$4),
		($1,$2,'user_ops',$4), ($1,$3,'user_ops',$4),
		($1,$2,'user_viewer',$4),
		($1,$2,'user_driver',$4), ($1,$2,'user_driver_2',$4)
		ON CONFLICT DO NOTHING`,
		tenant, brCasa, brNorth, now); err != nil {
		return err
	}

	// Chaos fixtures: OOS DVIR on veh6; expiring compliance on veh5.
	if err := must(`
		INSERT INTO dvir_templates (id, tenant_id, name, items, active) VALUES
		('dvir_tpl_demo',$1,'Pre-trip standard','["Lights","Tires","Brakes","Mirrors","Horn","Fluid levels"]'::jsonb,true)
		ON CONFLICT (id) DO NOTHING`, tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO dvir_submissions (id, tenant_id, vehicle_id, driver_id, template_id, status, notes, blocks_dispatch, submitted_at) VALUES
		('seed_dvir_oos',$1,$2,$3,'dvir_tpl_demo','failed','Brake issue — OOS',true,$4)`,
		tenant, veh6, drv5, now.Add(-2*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO dvir_defects (id, tenant_id, submission_id, item, severity, notes) VALUES
		('seed_dvir_def_1',$1,'seed_dvir_oos','Brakes','out_of_service','Soft pedal')`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO compliance_doc_types (id, tenant_id, name, entity_type, required, notes, created_at, updated_at) VALUES
		('seed_cdt_1',$1,'Registration','vehicle',true,'Carte grise',$2,$2),
		('seed_cdt_3',$1,'Technical inspection','vehicle',true,'Visite technique',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO compliance_docs (id, tenant_id, entity, entity_type, doc, expiry, status, doc_type_id, verification_status) VALUES
		('seed_cd_1',$1,$2,'vehicle','Registration','2027-03','valid','seed_cdt_1','verified'),
		('seed_cd_3',$1,$3,'vehicle','Technical inspection',$4,'expiring','seed_cdt_3','unverified')`,
		tenant, plate[veh1], plate[veh5], now.Add(5*24*time.Hour).Format("2006-01")); err != nil {
		return err
	}

	// Cold-chain channels (no excursions / no linked in-progress job).
	if err := must(`
		INSERT INTO coldchain_channels (id, tenant_id, vehicle_id, channel_key, label, unit, enabled, created_at, updated_at) VALUES
		('seed_cc_ch_temp_2',$1,$2,'temp_c','Cargo temp','°C',true,$4,$4),
		('seed_cc_ch_hum_2',$1,$2,'humidity_pct','Cargo humidity','%',true,$4,$4),
		('seed_cc_ch_door_2',$1,$2,'door_open','Rear door','',true,$4,$4),
		('seed_cc_ch_temp_8',$1,$3,'temp_c','Frozen cargo','°C',true,$4,$4),
		('seed_cc_ch_hum_8',$1,$3,'humidity_pct','Frozen humidity','%',true,$4,$4),
		('seed_cc_ch_door_8',$1,$3,'door_open','Rear door','',true,$4,$4)`,
		tenant, veh2, veh8, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO coldchain_thresholds (
			id, tenant_id, channel_id, min_value, max_value, duration_sec, severity, active, created_at, updated_at
		) VALUES
		('seed_cc_th_temp_2',$1,'seed_cc_ch_temp_2',2,8,60,'warning',true,$2,$2),
		('seed_cc_th_hum_2',$1,'seed_cc_ch_hum_2',40,80,300,'warning',true,$2,$2),
		('seed_cc_th_temp_8',$1,'seed_cc_ch_temp_8',-20,-15,120,'critical',true,$2,$2),
		('seed_cc_th_hum_8',$1,'seed_cc_ch_hum_8',20,60,300,'warning',true,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO coldchain_shipment_profiles (
			id, tenant_id, name, description, min_temp_c, max_temp_c, min_humidity_pct, max_humidity_pct,
			duration_sec, job_id, created_at, updated_at
		) VALUES
		('seed_csp_chilled',$1,'Chilled pharma','Simday chilled profile',2,8,40,80,60,'',$2,$2),
		('seed_csp_frozen',$1,'Frozen seafood','Simday frozen profile',-20,-15,20,60,120,'',$2,$2)`,
		tenant, now); err != nil {
		return err
	}

	// Waste registry (runs generated via HTTP during simday).
	mask := waste.WeekdayWeekdays | waste.WeekdaySat | waste.WeekdaySun
	if err := must(`
		INSERT INTO waste_contracts (id, tenant_id, name, municipality, code, reporting_period, sla_notes, starts_on, ends_on, active, notes, created_at, updated_at) VALUES
		('seed_wctr_1',$1,'Casa Municipal Collection','Casablanca','CAS-MUN-2026','weekly','Miss rate < 5%',$2::date,NULL,true,'Simday contract',$3,$3)`,
		tenant, now.Format("2006-01-02"), now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO waste_routes (id, tenant_id, contract_id, name, code, default_vehicle_id, default_driver_id, weekday_mask, active, notes, created_at, updated_at) VALUES
		('seed_wrt_1',$1,'seed_wctr_1','Ain Sebaa Loop','CAS-A',$2,$3,$4,true,'Morning municipal',$5,$5),
		('seed_wrt_2',$1,'seed_wctr_1','Centre Loop','CAS-B',$6,$7,$4,true,'Secondary loop — intentional misses',$5,$5)`,
		tenant, veh1, drv1, mask, now, veh7, drv6); err != nil {
		return err
	}
	lat1, lng1 := PlaceCasaDC[0]+0.008, PlaceCasaDC[1]-0.006
	lat2, lng2 := PlaceCasaCentre[0]-0.01, PlaceCasaCentre[1]-0.01
	lat3, lng3 := PlaceAnfa[0], PlaceAnfa[1]
	if err := must(`
		INSERT INTO waste_stops (id, tenant_id, route_id, seq, name, geofence_id, lat, lng, radius_m, notes, created_at, updated_at) VALUES
		('seed_wst_1',$1,'seed_wrt_1',0,'Ain Sebaa bin cluster','seed_gf_stop_waste_1',$2,$3,60,'',$8,$8),
		('seed_wst_2',$1,'seed_wrt_1',1,'Maarif residential','seed_gf_stop_waste_2',$4,$5,60,'',$8,$8),
		('seed_wst_3',$1,'seed_wrt_1',2,'Anfa corner','seed_gf_stop_waste_3',$6,$7,60,'',$8,$8),
		('seed_wst_4',$1,'seed_wrt_2',0,'Centre stop A','seed_gf_stop_calif',$9,$10,80,'',$8,$8),
		('seed_wst_5',$1,'seed_wrt_2',1,'Centre stop B','seed_gf_stop_sidi',$11,$12,80,'Will miss',$8,$8)`,
		tenant, lat1, lng1, lat2, lng2, lat3, lng3, now,
		PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1],
		PlaceSidiMaarouf[0], PlaceSidiMaarouf[1],
	); err != nil {
		return err
	}

	// Field-service presets (jobs created via HTTP).
	if err := must(`
		INSERT INTO field_service_presets (
			id, tenant_id, name, industry, customer_name, priority, notes, branch_id,
			sla_hours, default_window_minutes, stops, active, created_at, updated_at
		) VALUES
		('seed_fsp_1',$1,'Last-mile delivery','last_mile','',
		 'Medium','Simday FS preset',$2,2,120,
		 '[{"kind":"pickup","address":"Casablanca DC","lat":33.5892,"lng":-7.6328},{"kind":"delivery","address":"Californie","lat":33.5550,"lng":-7.6400}]'::jsonb,
		 true,$3,$3),
		('seed_fsp_sla',$1,'Urgent repair','field_service','',
		 'High','Tiny SLA for breach demo',$2,0,30,
		 '[{"kind":"service","address":"Rabat Hub","lat":33.9716,"lng":-6.8498}]'::jsonb,
		 true,$3,$3)`,
		tenant, brCasa, now); err != nil {
		return err
	}

	// School registry (no runs — materialize via HTTP).
	if err := seedSchoolRegistry(must, tenant, now, veh1, veh2, drv1, drv2); err != nil {
		return err
	}

	_ = must(`
		INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, branch_id, updated_at, deleted_at)
		VALUES ('seed_veh_deleted',$1,$2,'99999-Z-9','Retired Van','parked','','',$3,$4,$4)`,
		tenant, fleetID, brCasa, now)

	return nil
}

func seedSchoolRegistry(must func(string, ...any) error, tenant string, now time.Time, veh1, veh2, drv1, drv2 string) error {
	casaLat, casaLng := PlaceCasaCentre[0], PlaceCasaCentre[1]
	califLat, califLng := PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1]
	anfaLat, anfaLng := PlaceAnfa[0], PlaceAnfa[1]
	schoolLat, schoolLng := PlaceSchoolGate[0], PlaceSchoolGate[1]

	if err := must(`
		INSERT INTO school_students (
			id, tenant_id, first_name, last_name, external_ref, grade, class_name, status,
			medical_notes, notes, created_at, updated_at
		) VALUES
		('seed_sst_1',$1,'Amina','Alaoui','STU-1001','5','5-A','active','Peanut allergy','',$2,$2),
		('seed_sst_2',$1,'Youssef','Benali','STU-1002','5','5-A','active','','',$2,$2),
		('seed_sst_3',$1,'Sara','El Amrani','STU-1003','6','6-B','active','','',$2,$2),
		('seed_sst_4',$1,'Hassan','Idrissi','STU-1004','6','6-B','active','Asthma','',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_guardians (
			id, tenant_id, name, email, phone, notify_email, notify_sms, notify_push,
			notify_boarded, notify_arrival, notify_missed, quiet_hours_start, quiet_hours_end,
			notes, last_invited_at, created_at, updated_at
		) VALUES
		('seed_sgu_1',$1,'Fatima Alaoui','fatima.alaoui@example.ma','+212661100001',true,false,true,
		 true,true,true,'','','',$2,$2,$2),
		('seed_sgu_2',$1,'Karim Benali','karim.benali@example.ma','+212661100002',true,false,true,
		 true,true,true,'','','',NULL,$2,$2),
		('seed_sgu_3',$1,'Leila El Amrani','leila.elamrani@example.ma','+212661100003',true,false,true,
		 true,true,true,'','','',NULL,$2,$2),
		('seed_sgu_4',$1,'Nadia Idrissi','nadia.idrissi@example.ma','+212661100006',true,false,true,
		 true,true,true,'','','',NULL,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_guardian_links (id, tenant_id, student_id, guardian_id, relationship, primary_contact, created_at) VALUES
		('seed_sgl_1',$1,'seed_sst_1','seed_sgu_1','mother',true,$2),
		('seed_sgl_2',$1,'seed_sst_2','seed_sgu_2','father',true,$2),
		('seed_sgl_3',$1,'seed_sst_3','seed_sgu_3','mother',true,$2),
		('seed_sgl_4',$1,'seed_sst_4','seed_sgu_4','mother',true,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_routes (id, tenant_id, name, code, direction, active, notes, created_at, updated_at) VALUES
		('seed_srt_1',$1,'Casa Morning A','CMA','outbound',true,'Primary morning',$2,$2),
		('seed_srt_3',$1,'Casa Afternoon A','CAA','inbound',true,'Afternoon return',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_stops (
			id, tenant_id, route_id, seq, name, site_id, lat, lng, window_start, window_end,
			geofence_id, radius_m, notes, created_at, updated_at
		) VALUES
		('seed_ssp_1',$1,'seed_srt_1',0,'Depot Casa','seed_site_1',$2,$3,'07:15','07:25','',80,'',$9,$9),
		('seed_ssp_2',$1,'seed_srt_1',1,'Californie Stop','',$4,$5,'07:35','07:45','seed_gf_stop_calif',60,'',$9,$9),
		('seed_ssp_3',$1,'seed_srt_1',2,'Anfa Corner','',$6,$7,'07:45','07:55','',50,'',$9,$9),
		('seed_ssp_4',$1,'seed_srt_1',3,'School Gate','',$8,$10,'07:55','08:05','',50,'',$9,$9)`,
		tenant, casaLat, casaLng, califLat, califLng, anfaLat, anfaLng, schoolLat, now, schoolLng); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_stop_passengers (stop_id, tenant_id, student_id) VALUES
		('seed_ssp_1',$1,'seed_sst_1'),
		('seed_ssp_2',$1,'seed_sst_2'),
		('seed_ssp_2',$1,'seed_sst_3'),
		('seed_ssp_3',$1,'seed_sst_4')`,
		tenant); err != nil {
		return err
	}
	effFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	effTo := effFrom.AddDate(0, 6, 0)
	if err := must(`
		INSERT INTO school_route_assignments (
			id, tenant_id, route_id, vehicle_id, driver_id, status, effective_from, effective_to, notes, created_at, updated_at
		) VALUES
		('seed_sra_1',$1,'seed_srt_1',$2,$3,'active',$5,$6,'Morning A',$7,$7),
		('seed_sra_2',$1,'seed_srt_3',$4,$8,'active',$5,$6,'Afternoon A',$7,$7)`,
		tenant, veh1, drv1, veh2, effFrom, effTo, now, drv2); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_tenant_settings (
			tenant_id, position_source, precision_m, share_medical_with_driver, auto_board,
			corridor_radius_m, arrival_imminent_m, notify_parent_on_deviation, updated_at
		) VALUES ($1,'hybrid',50,false,false,200,500,true,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET updated_at = EXCLUDED.updated_at`,
		tenant, now); err != nil {
		return err
	}
	return nil
}

func nullableTime(ok bool, t time.Time) any {
	if !ok {
		return nil
	}
	return t
}

// SeedCount returns fleet size (default 8, floor 8). OSTOUL_SEED_COUNT still works for heavier worlds.
func SeedCount() int {
	n := 8
	if v := strings.TrimSpace(os.Getenv("OSTOUL_SEED_COUNT")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			n = parsed
		}
	}
	if n < 8 {
		n = 8
	}
	return n
}
